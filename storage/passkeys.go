package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/fullstorydev/grpcui/internal/webauthn"
)

// Passkey kinds.
const (
	// kindVirtual passkeys are made by grpcui's virtual authenticator; the
	// database holds their private keys.
	kindVirtual = "virtual"
	// kindDevice passkeys live on a real authenticator (Touch ID, a security
	// key); the database only records them.
	kindDevice = "device"
)

// Passkey statuses.
const (
	// statusPending passkeys were created but the server has not accepted
	// them yet.
	statusPending = "pending"
	// statusConfirmed passkeys were accepted by the server.
	statusConfirmed = "confirmed"
)

// Passkey is a stored passkey as returned by the API. It never includes the
// private key.
type Passkey struct {
	ID           int64   `json:"id"`
	Kind         string  `json:"kind"`
	Status       string  `json:"status"`
	RPID         string  `json:"rpId"`
	Origin       string  `json:"origin"`
	CredentialID string  `json:"credentialId"` // base64url
	UserID       string  `json:"userId"`       // base64url
	UserName     string  `json:"userName"`
	DisplayName  string  `json:"displayName"`
	PublicKey    string  `json:"publicKey"` // SubjectPublicKeyInfo, base64url
	SignCount    uint32  `json:"signCount"`
	CreatedAt    string  `json:"createdAt"`
	LastUsedAt   *string `json:"lastUsedAt"`
}

const passkeyColumns = `id, kind, status, rp_id, origin, credential_id, user_id, user_name, display_name, public_key, sign_count, created_at, last_used_at`

func scanPasskey(row interface{ Scan(...any) error }) (Passkey, error) {
	var p Passkey
	err := row.Scan(&p.ID, &p.Kind, &p.Status, &p.RPID, &p.Origin, &p.CredentialID, &p.UserID, &p.UserName,
		&p.DisplayName, &p.PublicKey, &p.SignCount, &p.CreatedAt, &p.LastUsedAt)
	return p, err
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func listPasskeys(ctx context.Context, q querier, where string, args ...any) ([]Passkey, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+passkeyColumns+` FROM passkeys `+where+` ORDER BY rp_id, user_name, id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func getPasskey(ctx context.Context, q querier, id int64) (Passkey, error) {
	return scanPasskey(q.QueryRowContext(ctx, `SELECT `+passkeyColumns+` FROM passkeys WHERE id = ?`, id))
}

func (s *Store) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	items, err := listPasskeys(r.Context(), s.db, "")
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// errNoPasskey says why no stored passkey can answer a login.
type errNoPasskey string

func (e errNoPasskey) Error() string { return string(e) }

// errAuthenticator is a failure of the authenticator itself.
type errAuthenticator struct{ error }

func (e errAuthenticator) Unwrap() error { return e.error }

// PasskeyProblem reports whether err, from CreatePasskey or SignWithPasskey,
// is about the options or the lack of a passkey, rather than a failure of the
// database or the authenticator.
func PasskeyProblem(err error) bool {
	return errors.As(err, new(*webauthn.Error)) || errors.As(err, new(errNoPasskey))
}

func passkeyError(w http.ResponseWriter, err error) {
	switch {
	case PasskeyProblem(err):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.As(err, new(errAuthenticator)):
		http.Error(w, "authenticator failed: "+err.Error(), http.StatusInternalServerError)
	default:
		dbError(w, err)
	}
}

// Passkeys returns all passkeys.
func (s *Store) Passkeys(ctx context.Context) ([]Passkey, error) {
	return listPasskeys(ctx, s.db, "")
}

// CreatePasskey makes a virtual passkey and stores it as pending. It returns
// it and the credential for the server. Call ConfirmPasskey once the server
// accepted it, or DiscardPasskey.
func (s *Store) CreatePasskey(ctx context.Context, opts webauthn.CreationOptions, origin string) (Passkey, json.RawMessage, error) {
	var lookupErr error
	exists := func(rpID string, credID []byte) bool {
		var n int
		err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM passkeys WHERE rp_id = ? AND credential_id = ? AND status = ?`,
			rpID, webauthn.EncodeBinary(credID), statusConfirmed).Scan(&n)
		if err != nil {
			lookupErr = err
		}
		return n > 0
	}
	pk, cred, err := webauthn.Create(opts, origin, exists)
	if lookupErr != nil {
		return Passkey{}, nil, lookupErr
	}
	if err != nil {
		return Passkey{}, nil, errAuthenticator{err}
	}
	der, err := webauthn.MarshalPrivateKey(pk.PrivateKey)
	if err != nil {
		return Passkey{}, nil, errAuthenticator{err}
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO passkeys (kind, status, rp_id, origin, credential_id, user_id, user_name, display_name, public_key, private_key, sign_count, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		kindVirtual, statusPending, pk.RPID, strings.TrimSuffix(origin, "/"), webauthn.EncodeBinary(pk.CredentialID),
		webauthn.EncodeBinary(pk.UserID), pk.UserName, pk.DisplayName, webauthn.EncodeBinary(pk.PublicKey()), der, now())
	if err != nil {
		return Passkey{}, nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Passkey{}, nil, err
	}
	p, err := getPasskey(ctx, s.db, id)
	return p, cred, err
}

// SignWithPasskey answers a login challenge with a virtual passkey: the one
// with the given id or, if that is 0, the most recently used one that the
// options allow. It returns that one and the credential for the server.
func (s *Store) SignWithPasskey(ctx context.Context, opts webauthn.RequestOptions, origin string, id int64) (Passkey, json.RawMessage, error) {
	rpID, err := opts.ResolveRPID(origin)
	if err != nil {
		return Passkey{}, nil, errAuthenticator{err}
	}
	var p Passkey
	var cred json.RawMessage
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		chosen, chosenID, err := choosePasskey(ctx, tx, opts, rpID, id)
		if err != nil {
			return err
		}
		if cred, err = webauthn.Get(opts, origin, chosen); err != nil {
			return errAuthenticator{err}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET sign_count = ?, last_used_at = ? WHERE id = ?`,
			chosen.SignCount, now(), chosenID); err != nil {
			return err
		}
		p, err = getPasskey(ctx, tx, chosenID)
		return err
	})
	return p, cred, err
}

func choosePasskey(ctx context.Context, tx *sql.Tx, opts webauthn.RequestOptions, rpID string, wantID int64) (*webauthn.Passkey, int64, error) {
	query := `SELECT id, credential_id, user_id, user_name, display_name, private_key, sign_count FROM passkeys
		WHERE kind = ? AND status = ? AND rp_id = ?`
	args := []any{kindVirtual, statusConfirmed, rpID}
	if wantID != 0 {
		query += ` AND id = ?`
		args = append(args, wantID)
	}
	query += ` ORDER BY COALESCE(last_used_at, created_at) DESC, id DESC`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	considered := 0
	for rows.Next() {
		var id int64
		var credID, userID string
		var der []byte
		pk := &webauthn.Passkey{RPID: rpID}
		if err := rows.Scan(&id, &credID, &userID, &pk.UserName, &pk.DisplayName, &der, &pk.SignCount); err != nil {
			return nil, 0, err
		}
		considered++
		if pk.CredentialID, err = webauthn.DecodeBinary(credID); err != nil {
			continue
		}
		if ok, err := opts.Allows(pk.CredentialID); err != nil {
			return nil, 0, errAuthenticator{err}
		} else if !ok {
			continue
		}
		pk.UserID, _ = webauthn.DecodeBinary(userID)
		if pk.PrivateKey, err = webauthn.ParsePrivateKey(der); err != nil {
			return nil, 0, fmt.Errorf("passkey %d has a bad private key: %w", id, err)
		}
		return pk, id, nil
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	switch {
	case wantID != 0 && considered == 0:
		return nil, 0, errNoPasskey(fmt.Sprintf("passkey %d is not a confirmed grpcui passkey for %s", wantID, rpID))
	case considered == 0:
		return nil, 0, errNoPasskey("grpcui has no confirmed passkeys for " + rpID + "; run a registration flow first")
	}
	return nil, 0, errNoPasskey("the server's allowCredentials doesn't include any of grpcui's passkeys for " + rpID)
}

// ConfirmPasskey keeps a passkey that the server accepted.
func (s *Store) ConfirmPasskey(ctx context.Context, id int64) (bool, error) {
	return s.changeOne(ctx, `UPDATE passkeys SET status = ? WHERE id = ?`, statusConfirmed, id)
}

// DiscardPasskey removes a passkey that the server didn't accept. It leaves
// confirmed ones alone.
func (s *Store) DiscardPasskey(ctx context.Context, id int64) error {
	_, err := s.changeOne(ctx, `DELETE FROM passkeys WHERE id = ? AND status = ?`, id, statusPending)
	return err
}

func (s *Store) handleCreatePasskey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Options *webauthn.CreationOptions `json:"options"`
		Origin  string                    `json:"origin"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Options == nil {
		http.Error(w, "options is required", http.StatusBadRequest)
		return
	}
	p, cred, err := s.CreatePasskey(r.Context(), *body.Options, body.Origin)
	if err != nil {
		passkeyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkey": p, "credential": cred})
}

func (s *Store) handleSignWithPasskey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Options *webauthn.RequestOptions `json:"options"`
		Origin  string                   `json:"origin"`
		ID      int64                    `json:"id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Options == nil {
		http.Error(w, "options is required", http.StatusBadRequest)
		return
	}
	p, cred, err := s.SignWithPasskey(r.Context(), *body.Options, body.Origin, body.ID)
	if err != nil {
		passkeyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkey": p, "credential": cred})
}

// handleRecordPasskey records a passkey made by a real authenticator, which
// keeps its private key.
func (s *Store) handleRecordPasskey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RPID         string `json:"rpId"`
		Origin       string `json:"origin"`
		CredentialID string `json:"credentialId"`
		UserID       string `json:"userId"`
		UserName     string `json:"userName"`
		DisplayName  string `json:"displayName"`
		PublicKey    string `json:"publicKey"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.RPID) == "" || body.CredentialID == "" {
		http.Error(w, "rpId and credentialId are required", http.StatusBadRequest)
		return
	}
	norm := func(name, v string) (string, bool) {
		if v == "" {
			return "", true
		}
		b, err := webauthn.DecodeBinary(v)
		if err != nil {
			http.Error(w, name+" is not base64", http.StatusBadRequest)
			return "", false
		}
		return webauthn.EncodeBinary(b), true
	}
	credID, ok := norm("credentialId", body.CredentialID)
	if !ok {
		return
	}
	userID, ok := norm("userId", body.UserID)
	if !ok {
		return
	}
	pub, ok := norm("publicKey", body.PublicKey)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`INSERT INTO passkeys (kind, status, rp_id, origin, credential_id, user_id, user_name, display_name, public_key, sign_count, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		kindDevice, statusPending, strings.TrimSpace(body.RPID), strings.TrimSuffix(body.Origin, "/"), credID, userID,
		body.UserName, body.DisplayName, pub, now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			http.Error(w, "this passkey is already recorded", http.StatusConflict)
			return
		}
		dbError(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		dbError(w, err)
		return
	}
	p, err := getPasskey(r.Context(), s.db, id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleConfirmPasskey marks a passkey as accepted by the server.
func (s *Store) handleConfirmPasskey(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(), `UPDATE passkeys SET status = ? WHERE id = ?`, statusConfirmed, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, "passkey not found", http.StatusNotFound)
		return
	}
	p, err := getPasskey(r.Context(), s.db, id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Store) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(), `DELETE FROM passkeys WHERE id = ?`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, "passkey not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ----- flows -----

// PasskeyFlow is a saved passkey flow: which RPCs begin and finish a passkey
// ceremony and how their fields map to and from the passkey. The web form
// defines and runs it; the store only checks its outline.
type PasskeyFlow struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	Flow      json.RawMessage `json:"flow"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

type validFlow struct {
	name, kind, flow string
}

func parseFlow(raw json.RawMessage) (validFlow, error) {
	var in struct {
		Name string          `json:"name"`
		Kind string          `json:"kind"`
		Flow json.RawMessage `json:"flow"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return validFlow{}, fmt.Errorf("not a valid flow: %v", err)
	}
	v := validFlow{name: strings.TrimSpace(in.Name), kind: in.Kind}
	if v.name == "" {
		return v, fmt.Errorf("name must not be empty")
	}
	if v.kind != "register" && v.kind != "login" {
		return v, fmt.Errorf(`kind must be "register" or "login"`)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(in.Flow, &obj); err != nil || obj == nil {
		return v, fmt.Errorf("flow must be a JSON object")
	}
	canon, err := canonicalJSON(in.Flow)
	if err != nil {
		return v, err
	}
	v.flow = string(canon)
	return v, nil
}

const flowColumns = `id, name, kind, flow, created_at, updated_at`

func scanFlow(row interface{ Scan(...any) error }) (PasskeyFlow, error) {
	var f PasskeyFlow
	var body string
	err := row.Scan(&f.ID, &f.Name, &f.Kind, &body, &f.CreatedAt, &f.UpdatedAt)
	f.Flow = json.RawMessage(body)
	return f, err
}

func (s *Store) getFlow(ctx context.Context, id int64) (PasskeyFlow, error) {
	return scanFlow(s.db.QueryRowContext(ctx, `SELECT `+flowColumns+` FROM passkey_flows WHERE id = ?`, id))
}

func listPasskeyFlows(ctx context.Context, q querier) ([]PasskeyFlow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+flowColumns+` FROM passkey_flows ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []PasskeyFlow{}
	for rows.Next() {
		f, err := scanFlow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (s *Store) handleListFlows(w http.ResponseWriter, r *http.Request) {
	items, err := listPasskeyFlows(r.Context(), s.db)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Store) handleAddFlow(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseFlow(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t := now()
	res, err := s.db.ExecContext(r.Context(),
		`INSERT INTO passkey_flows (name, kind, flow, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		v.name, v.kind, v.flow, t, t)
	if err != nil {
		dbError(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		dbError(w, err)
		return
	}
	f, err := s.getFlow(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Store) handleUpdateFlow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseFlow(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE passkey_flows SET name = ?, kind = ?, flow = ?, updated_at = ? WHERE id = ?`,
		v.name, v.kind, v.flow, now(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, "flow not found", http.StatusNotFound)
		return
	}
	f, err := s.getFlow(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Store) handleDeleteFlow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(), `DELETE FROM passkey_flows WHERE id = ?`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, "flow not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleImportFlows imports passkey flows in one transaction, like saved
// requests: a flow stored with the same name (or a numbered name an import
// gave it), kind and definition is skipped; a name clash gets a numbered
// name. Passkeys themselves are never imported or exported.
func (s *Store) handleImportFlows(w http.ResponseWriter, r *http.Request) {
	raws, ok := readItems(w, r)
	if !ok {
		return
	}
	items, ok := parseItems(w, raws, parseFlow)
	if !ok {
		return
	}
	ctx := r.Context()
	res := importResult{Items: []importedItem{}}
	err := func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		t := now()
		for _, v := range items {
			// the kind is part of what makes two flows the same
			rows, err := namedRows(ctx, tx, "passkey_flows", "kind || ' ' || flow", "")
			if err != nil {
				return err
			}
			if err := importNamed(rows, v.name, v.kind+" "+v.flow, func(name string) (int64, error) {
				return insertID(ctx, tx,
					`INSERT INTO passkey_flows (name, kind, flow, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
					name, v.kind, v.flow, t, t)
			}, &res); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
