package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// HeaderRow is one header of a scope. In JSON, a row is on unless "enabled"
// is false.
type HeaderRow struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (h *HeaderRow) UnmarshalJSON(b []byte) error {
	var in struct {
		Name    string `json:"name"`
		Value   string `json:"value"`
		Enabled any    `json:"enabled"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*h = HeaderRow{Name: in.Name, Value: in.Value, Enabled: in.Enabled != false}
	return nil
}

// settings are the request headers and selected environment of a server.
type settings struct {
	Scopes        map[string][]HeaderRow `json:"scopes"`
	EnvironmentID int64                  `json:"environmentId"`
}

// CallContext is a consistent view of everything a call depends on.
type CallContext struct {
	Globals      Environment
	Environment  *Environment  // the selected one, or nil
	Environments []Environment // all of them, the globals first
	Scopes       map[string][]HeaderRow
	// Permissions are those of the server and the selected environment only.
	Permissions []Permission
}

// CallContext reads what a call to the server with the given id depends on.
// It reads it all in one transaction, which doesn't wait for writers.
func (s *Store) CallContext(ctx context.Context, serverID string) (*CallContext, error) {
	return s.callContext(ctx, serverID, nil)
}

// CallContextIn is CallContext with the given environment (0 for none) in
// place of the selected one. It returns ErrEnvironmentChanged if there is no
// such environment.
func (s *Store) CallContextIn(ctx context.Context, serverID string, environmentID int64) (*CallContext, error) {
	return s.callContext(ctx, serverID, &environmentID)
}

func (s *Store) callContext(ctx context.Context, serverID string, in *int64) (*CallContext, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	set, err := readSettings(ctx, tx, serverID)
	if err != nil {
		return nil, err
	}
	envs, err := listEnvironments(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in != nil {
		set.EnvironmentID = *in
	}
	cc := &CallContext{Environments: envs, Scopes: set.Scopes}
	var envID int64
	for i := range envs {
		switch {
		case envs[i].Global:
			cc.Globals = envs[i]
		case envs[i].ID == set.EnvironmentID:
			cc.Environment = &envs[i]
			envID = envs[i].ID
		}
	}
	if in != nil && envID != *in {
		return nil, ErrEnvironmentChanged
	}
	all, err := listPermissions(ctx, tx, serverID)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.EnvironmentID == envID {
			cc.Permissions = append(cc.Permissions, p)
		}
	}
	return cc, nil
}

func readSettings(ctx context.Context, tx *sql.Tx, target string) (settings, error) {
	out := settings{Scopes: map[string][]HeaderRow{}}
	rows, err := tx.QueryContext(ctx, `SELECT scope, headers FROM metadata_scopes WHERE target = ?`, target)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var scope, body string
		if err := rows.Scan(&scope, &body); err != nil {
			return out, err
		}
		headers := []HeaderRow{}
		if err := json.Unmarshal([]byte(body), &headers); err != nil {
			return out, err
		}
		out.Scopes[scope] = headers
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `SELECT environment_id FROM selected_environments WHERE target = ?`, target).Scan(&out.EnvironmentID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return out, err
}

func validScope(scope string) bool {
	if scope == "global" {
		return true
	}
	kind, name, ok := strings.Cut(scope, ":")
	return ok && name != "" && (kind == "pkg" || kind == "svc" || kind == "mtd")
}

func putScope(ctx context.Context, tx *sql.Tx, target, scope string, headers []HeaderRow) error {
	if headers == nil {
		headers = []HeaderRow{}
	}
	body, err := json.Marshal(headers)
	if err != nil {
		return err
	}
	// an empty scope keeps its row, so that an import doesn't bring back
	// headers that were removed
	_, err = tx.ExecContext(ctx,
		`INSERT INTO metadata_scopes (target, scope, headers, updated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (target, scope) DO UPDATE SET headers = excluded.headers, updated_at = excluded.updated_at`,
		target, scope, string(body), now())
	return err
}

// errCantSelect says why an environment can't be the selected one.
type errCantSelect string

func (e errCantSelect) Error() string { return string(e) }

func selectEnvironment(ctx context.Context, tx *sql.Tx, target string, id int64) error {
	if id != 0 {
		var global bool
		err := tx.QueryRowContext(ctx, `SELECT is_global FROM environments WHERE id = ?`, id).Scan(&global)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return errCantSelect("unknown environment")
		case err != nil:
			return err
		case global:
			return errCantSelect("the global variables can't be selected")
		}
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO selected_environments (target, environment_id, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT (target) DO UPDATE SET environment_id = excluded.environment_id, updated_at = excluded.updated_at`,
		target, id, now())
	return err
}

// inTx runs fn in a transaction and commits it if fn succeeds.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	target, ok := targetParam(w, r)
	if !ok {
		return
	}
	tx, err := s.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		dbError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	set, err := readSettings(r.Context(), tx, target)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

func (s *Store) handlePutScope(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target  *string      `json:"target"`
		Scope   string       `json:"scope"`
		Headers *[]HeaderRow `json:"headers"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	switch {
	case body.Target == nil:
		http.Error(w, "missing target", http.StatusBadRequest)
		return
	case !validScope(body.Scope):
		http.Error(w, "invalid scope", http.StatusBadRequest)
		return
	case body.Headers == nil:
		http.Error(w, "missing headers", http.StatusBadRequest)
		return
	}
	if err := s.inTx(r.Context(), func(tx *sql.Tx) error {
		return putScope(r.Context(), tx, *body.Target, body.Scope, *body.Headers)
	}); err != nil {
		dbError(w, err)
		return
	}
	s.changed("settings")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) handlePutSelectedEnvironment(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target        *string `json:"target"`
		EnvironmentID *int64  `json:"environmentId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Target == nil {
		http.Error(w, "missing target", http.StatusBadRequest)
		return
	}
	if body.EnvironmentID == nil {
		http.Error(w, "missing environmentId", http.StatusBadRequest)
		return
	}
	err := s.inTx(r.Context(), func(tx *sql.Tx) error {
		return selectEnvironment(r.Context(), tx, *body.Target, *body.EnvironmentID)
	})
	var cant errCantSelect
	if errors.As(err, &cant) {
		http.Error(w, cant.Error(), http.StatusBadRequest)
		return
	} else if err != nil {
		dbError(w, err)
		return
	}
	s.changed("settings")
	w.WriteHeader(http.StatusNoContent)
}

// handleImportSettings takes over the settings a browser kept by itself
// before they were stored here. What is stored already wins.
func (s *Store) handleImportSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target        *string                    `json:"target"`
		Scopes        map[string]json.RawMessage `json:"scopes"`
		EnvironmentID int64                      `json:"environmentId"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Target == nil {
		http.Error(w, "missing target", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	res := struct {
		Imported []string `json:"imported"`
		Skipped  []string `json:"skipped"`
		Settings settings `json:"settings"`
	}{Imported: []string{}, Skipped: []string{}}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		stored, err := readSettings(ctx, tx, *body.Target)
		if err != nil {
			return err
		}
		for scope, raw := range body.Scopes {
			var headers []HeaderRow
			if !validScope(scope) || json.Unmarshal(raw, &headers) != nil || len(headers) == 0 {
				continue
			}
			if have, ok := stored.Scopes[scope]; ok {
				if !slices.Equal(have, headers) {
					res.Skipped = append(res.Skipped, scope)
				}
				continue
			}
			if err := putScope(ctx, tx, *body.Target, scope, headers); err != nil {
				return err
			}
			res.Imported = append(res.Imported, scope)
		}
		slices.Sort(res.Imported)
		slices.Sort(res.Skipped)

		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM selected_environments WHERE target = ?`, *body.Target).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			// this also records that nothing is selected, so that a later
			// import doesn't select an environment
			err := selectEnvironment(ctx, tx, *body.Target, body.EnvironmentID)
			if _, cant := err.(errCantSelect); cant {
				err = selectEnvironment(ctx, tx, *body.Target, 0)
			}
			if err != nil {
				return fmt.Errorf("failed to select the environment: %w", err)
			}
		}
		res.Settings, err = readSettings(ctx, tx, *body.Target)
		return err
	})
	if err != nil {
		dbError(w, err)
		return
	}
	s.changed("settings")
	writeJSON(w, http.StatusOK, res)
}
