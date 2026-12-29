package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// This file has what the assistant can change besides its history. Its
// variables and headers go only to environments that it made itself, and never
// to one that is selected.

var (
	// ErrNotAssistants is returned for an environment that the user made.
	ErrNotAssistants = errors.New("the environment belongs to the user")
	// ErrEnvironmentSelected is returned for changes of an environment that
	// the user has selected.
	ErrEnvironmentSelected = errors.New("the user has the environment selected")
	// ErrTooManyEnvironments is returned instead of making another one.
	ErrTooManyEnvironments = errors.New("the assistant has too many environments")
	// ErrFlowsChanged is returned by ImportFlows if it would do something
	// else than expected.
	ErrFlowsChanged = errors.New("the stored flows have changed")
)

const (
	maxAssistantEnvironments = 50
	maxAssistantVars         = 500
)

// AssistantEnvironment returns the assistant's environment with the given
// name. If there is none, it makes it if create is set, or else returns an
// error that is sql.ErrNoRows.
func (s *Store) AssistantEnvironment(ctx context.Context, name string, create bool) (env Environment, created bool, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		get := func() (Environment, error) {
			return scanEnvironment(tx.QueryRowContext(ctx, `SELECT `+environmentColumns+` FROM environments WHERE name = ?`, name))
		}
		env, err = get()
		if err == nil && env.Source != SourceAssistant {
			return ErrNotAssistants
		}
		if !create || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM environments WHERE source = ?`, SourceAssistant).Scan(&n); err != nil {
			return err
		}
		if n >= maxAssistantEnvironments {
			return ErrTooManyEnvironments
		}
		t := now()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO environments (name, is_global, vars, source, created_at, updated_at) VALUES (?, 0, '[]', ?, ?, ?)`,
			name, SourceAssistant, t, t); err != nil {
			return err
		}
		created = true
		env, err = get()
		return err
	})
	if err == nil && created {
		s.changed("settings")
	}
	return env, created, err
}

// RemoveUnusedEnvironment removes an environment of the assistant if nothing
// was saved in it and it isn't selected.
func (s *Store) RemoveUnusedEnvironment(ctx context.Context, id int64) error {
	ok, err := s.changeOne(ctx, `DELETE FROM environments WHERE id = ? AND source = ? AND vars = '[]' AND headers = '[]'
		AND id NOT IN (SELECT environment_id FROM selected_environments)
		AND id NOT IN (SELECT environment_id FROM assistant_permissions)`, id, SourceAssistant)
	if ok {
		s.changed("settings")
	}
	return err
}

// CheckAssistantEnvironment returns the error that a change of the
// environment would return.
func (s *Store) CheckAssistantEnvironment(ctx context.Context, id int64) error {
	_, err := assistantEnvironment(ctx, s.db, id)
	return err
}

func assistantEnvironment(ctx context.Context, q querier, id int64) (Environment, error) {
	env, err := scanEnvironment(q.QueryRowContext(ctx, `SELECT `+environmentColumns+` FROM environments WHERE id = ?`, id))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return env, ErrEnvironmentChanged
	case err != nil:
		return env, err
	case env.Source != SourceAssistant || env.Global:
		return env, ErrNotAssistants
	}
	var selected bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM selected_environments WHERE environment_id = ?)`, id).Scan(&selected); err != nil {
		return env, err
	}
	if selected {
		return env, ErrEnvironmentSelected
	}
	return env, nil
}

func (s *Store) changeAssistantEnvironment(ctx context.Context, id int64, change func(env *Environment) error) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		env, err := assistantEnvironment(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := change(&env); err != nil {
			return err
		}
		vars, err := json.Marshal(env.Vars)
		if err != nil {
			return err
		}
		if env.Headers == nil {
			env.Headers = []HeaderRow{}
		}
		headers, err := json.Marshal(env.Headers)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE environments SET vars = ?, headers = ?, updated_at = ? WHERE id = ?`,
			string(vars), string(headers), now(), id)
		return err
	})
	if err == nil {
		s.changed("settings")
	}
	return err
}

// SetAssistantVariable sets a variable in an environment of the assistant.
// One that is secret stays so.
func (s *Store) SetAssistantVariable(ctx context.Context, environmentID int64, name, value string, secret, fromAnswer bool) error {
	if name = strings.TrimSpace(name); name == "" || strings.ContainsAny(name, "{} \t\r\n") {
		return fmt.Errorf("%q isn't a name for a variable", name)
	}
	return s.changeAssistantEnvironment(ctx, environmentID, func(env *Environment) error {
		if i := slices.IndexFunc(env.Vars, func(v Variable) bool { return v.Name == name }); i >= 0 {
			v := &env.Vars[i]
			v.Value, v.Enabled, v.Secret, v.FromAnswer = value, true, v.Secret || secret, fromAnswer
			return nil
		}
		if len(env.Vars) >= maxAssistantVars {
			return errors.New("the environment has too many variables")
		}
		env.Vars = append(env.Vars, Variable{Name: name, Value: value, Enabled: true, Secret: secret, FromAnswer: fromAnswer})
		return nil
	})
}

// RemoveAssistantVariable removes a variable from an environment of the
// assistant, and the environment's headers that use it. It returns false if
// there is no such variable.
func (s *Store) RemoveAssistantVariable(ctx context.Context, environmentID int64, name string, uses func(header string) bool) (bool, error) {
	found := false
	err := s.changeAssistantEnvironment(ctx, environmentID, func(env *Environment) error {
		n := len(env.Vars)
		env.Vars = slices.DeleteFunc(env.Vars, func(v Variable) bool { return v.Name == name })
		if found = len(env.Vars) < n; found {
			env.Headers = slices.DeleteFunc(env.Headers, func(h HeaderRow) bool { return uses(h.Value) })
		}
		return nil
	})
	return found, err
}

// SetAssistantHeader sets a header that the assistant's calls in one of its
// environments send.
func (s *Store) SetAssistantHeader(ctx context.Context, environmentID int64, name, value string) error {
	return s.changeAssistantEnvironment(ctx, environmentID, func(env *Environment) error {
		env.Headers = SetHeader(env.Headers, name, value)
		return nil
	})
}

// SetHeader returns rows with the header set to value.
func SetHeader(rows []HeaderRow, name, value string) []HeaderRow {
	name = strings.TrimSpace(name)
	rows = slices.DeleteFunc(slices.Clone(rows), func(h HeaderRow) bool { return strings.EqualFold(strings.TrimSpace(h.Name), name) })
	return append(rows, HeaderRow{Name: name, Value: value, Enabled: true})
}

// Flows returns all flows, as of one moment.
func (s *Store) Flows(ctx context.Context) (passkeyFlows []PasskeyFlow, rpcFlows []RPCFlow, err error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if passkeyFlows, err = listPasskeyFlows(ctx, tx); err != nil {
		return nil, nil, err
	}
	rpcFlows, err = listRPCFlows(ctx, tx)
	return passkeyFlows, rpcFlows, err
}

// FlowImport is what to import. The items have the format of export files.
type FlowImport struct {
	PasskeyFlows, RPCFlows []json.RawMessage
	// Replace says to replace a flow with the same name, instead of giving the
	// new one another name.
	Replace bool
}

// What ImportFlows does with a flow.
const (
	ImportAdded    = "added"
	ImportSkipped  = "skipped" // it is already there
	ImportRenamed  = "renamed" // added under another name
	ImportReplaced = "replaced"
	ImportInvalid  = "invalid"
)

// ImportedFlow says what an import does with one flow.
type ImportedFlow struct {
	Type   string // "passkey" or "rpc"
	Name   string // as given
	Stored string // the name it has now
	Status string
	Error  string // why it is invalid
	// Before is the definition that is replaced.
	Before string
}

// ImportFlows imports flows, all or nothing: if one is invalid, it changes
// nothing. With dryRun, it only says what it would do. If expect isn't nil and
// it would do something else, it returns ErrFlowsChanged.
func (s *Store) ImportFlows(ctx context.Context, in FlowImport, dryRun bool, expect []ImportedFlow) ([]ImportedFlow, error) {
	var out []ImportedFlow
	errStop := errors.New("nothing to commit")
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if out, err = importFlows(ctx, tx, in); err != nil {
			return err
		}
		if expect != nil && !slices.Equal(expect, out) {
			return ErrFlowsChanged
		}
		if dryRun || slices.ContainsFunc(out, func(f ImportedFlow) bool { return f.Status == ImportInvalid }) {
			return errStop
		}
		return nil
	})
	if errors.Is(err, errStop) {
		return out, nil
	}
	if err == nil {
		s.changed("library")
	}
	return out, err
}

func importFlows(ctx context.Context, tx *sql.Tx, in FlowImport) ([]ImportedFlow, error) {
	var out []ImportedFlow
	invalid := func(kind string, raw json.RawMessage, name string, err error) {
		if name == "" {
			var v struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(raw, &v)
			name = v.Name
		}
		out = append(out, ImportedFlow{Type: kind, Name: name, Status: ImportInvalid, Error: err.Error()})
	}

	ids := map[string]int64{} // of passkey flows, by the name in the file
	broken := map[string]bool{}
	for _, raw := range in.PasskeyFlows {
		v, err := parseFlow(raw)
		if err == nil {
			err = checkPasskeyFlow(v.flow)
		}
		if err == nil && (ids[v.name] != 0 || broken[v.name]) {
			err = errors.New("the file has two passkey flows with this name")
		}
		if err != nil {
			broken[v.name] = true
			invalid("passkey", raw, v.name, err)
			continue
		}
		rows, err := namedRows(ctx, tx, "passkey_flows", "kind || ' ' || flow", "")
		if err != nil {
			return nil, err
		}
		f, id, err := importFlow(ctx, tx, rows, "passkey", v.name, v.kind+" "+v.flow, in.Replace,
			`INSERT INTO passkey_flows (name, created_at, updated_at, kind, flow) VALUES (?, ?, ?, ?, ?)`,
			`UPDATE passkey_flows SET updated_at = ?, kind = ?, flow = ? WHERE id = ?`, v.kind, v.flow)
		if err != nil {
			return nil, err
		}
		ids[v.name] = id
		out = append(out, f)
	}

	stored, err := namedRows(ctx, tx, "passkey_flows", "flow", "")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, raw := range in.RPCFlows {
		v, err := parseRPCFlow(raw)
		if err == nil && seen[v.name] {
			err = errors.New("the file has two flows with this name")
		}
		if err == nil {
			seen[v.name] = true
			v.flow, err = linkPasskeySteps(v.flow, func(name string, id int64) (int64, error) {
				if name == "" {
					if !slices.ContainsFunc(stored, func(r namedRow) bool { return r.id == id }) {
						return 0, fmt.Errorf("there is no passkey flow with id %d", id)
					}
					return id, nil
				}
				if broken[name] {
					return 0, fmt.Errorf("its passkey flow %q is invalid", name)
				}
				if id := ids[name]; id != 0 {
					return id, nil
				}
				for _, r := range stored {
					if r.name == name {
						return r.id, nil
					}
				}
				return 0, fmt.Errorf("there is no passkey flow %q, in the file or in grpcui", name)
			})
		}
		if err != nil {
			invalid("rpc", raw, v.name, err)
			continue
		}
		rows, err := namedRows(ctx, tx, "rpc_flows", "flow", "")
		if err != nil {
			return nil, err
		}
		f, _, err := importFlow(ctx, tx, rows, "rpc", v.name, v.flow, in.Replace,
			`INSERT INTO rpc_flows (name, created_at, updated_at, flow) VALUES (?, ?, ?, ?)`,
			`UPDATE rpc_flows SET updated_at = ?, flow = ? WHERE id = ?`, v.flow)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func importFlow(ctx context.Context, tx *sql.Tx, rows []namedRow, kind, name, body string, replace bool, insert, update string, values ...any) (ImportedFlow, int64, error) {
	f := ImportedFlow{Type: kind, Name: name, Stored: name}
	if replace {
		var same []namedRow
		for _, r := range rows {
			if r.name == name {
				same = append(same, r)
			}
		}
		if len(same) > 1 {
			// also if one is the same: the assistant must not learn that
			f.Status, f.Error = ImportInvalid, "grpcui has several flows with this name, so it can't tell which one to replace"
			return f, 0, nil
		}
		for _, r := range same {
			if r.body == body {
				f.Status = ImportSkipped
				return f, r.id, nil
			}
		}
		if len(same) == 1 {
			f.Status, f.Before = ImportReplaced, same[0].body
			_, err := tx.ExecContext(ctx, update, slices.Concat([]any{now()}, values, []any{same[0].id})...)
			return f, same[0].id, err
		}
	}
	var res importResult
	err := importNamed(rows, name, body, func(stored string) (int64, error) {
		t := now()
		return insertID(ctx, tx, insert, slices.Concat([]any{stored, t, t}, values)...)
	}, &res)
	if err != nil {
		return f, 0, err
	}
	f.Stored = res.Items[0].Name
	switch {
	case res.Skipped > 0:
		f.Status = ImportSkipped
	case res.Renamed > 0:
		f.Status = ImportRenamed
	default:
		f.Status = ImportAdded
	}
	return f, res.Items[0].ID, nil
}

// checkPasskeyFlow checks more than parseFlow, which also has to accept flows
// that the user is still editing.
func checkPasskeyFlow(flow string) error {
	type call struct {
		Service string `json:"service"`
		Method  string `json:"method"`
	}
	var f struct {
		Authenticator string                     `json:"authenticator"`
		Begin         call                       `json:"begin"`
		Finish        call                       `json:"finish"`
		Map           map[string]json.RawMessage `json:"map"`
		Result        map[string]json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(flow), &f); err != nil {
		return fmt.Errorf("not a valid flow: %v", err)
	}
	switch {
	case f.Begin.Service == "" || f.Begin.Method == "":
		return errors.New("begin needs a service and a method")
	case f.Finish.Service == "" || f.Finish.Method == "":
		return errors.New("finish needs a service and a method")
	case len(f.Map) == 0:
		return errors.New("map must say where the options come from")
	case len(f.Result) == 0:
		return errors.New("result must say where the credential goes")
	}
	return nil
}

// linkPasskeySteps replaces the names of passkey flows in steps by ids.
func linkPasskeySteps(flow string, find func(name string, id int64) (int64, error)) (string, error) {
	var body map[string]json.RawMessage
	var steps []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(flow), &body); err != nil {
		return "", err
	}
	if err := json.Unmarshal(body["steps"], &steps); err != nil {
		return "", err
	}
	for i, st := range steps {
		var ref struct {
			Type string `json:"type"`
			Name string `json:"passkeyFlow"`
			ID   int64  `json:"passkeyFlowId"`
		}
		b, err := json.Marshal(st)
		if err != nil {
			return "", err
		}
		if err := json.Unmarshal(b, &ref); err != nil {
			return "", err
		}
		if ref.Type != "passkey" {
			continue
		}
		id, err := find(ref.Name, ref.ID)
		if err != nil {
			return "", fmt.Errorf("step %d: %w", i+1, err)
		}
		delete(st, "passkeyFlow")
		st["passkeyFlowId"] = json.RawMessage(fmt.Sprint(id))
	}
	var err error
	if body["steps"], err = json.Marshal(steps); err != nil {
		return "", err
	}
	out, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	canon, err := canonicalJSON(out)
	return string(canon), err
}

// SavedRequest is a request that the user saved.
type SavedRequest = savedRequest

// SavedRequests returns all saved requests.
func (s *Store) SavedRequests(ctx context.Context) ([]SavedRequest, error) {
	return s.listSaved(ctx)
}

// CheckSavedRequest returns what is wrong with a request in the format of
// export files, or nil.
func CheckSavedRequest(raw json.RawMessage) error {
	_, err := parseSavedRequest(raw)
	return err
}

// SaveRequest saves a request in the format of export files. If the name is
// taken by another request of the same method, it gets a number; if the same
// request is already there, the status is ImportSkipped. With dryRun, it only
// says what it would do.
func (s *Store) SaveRequest(ctx context.Context, raw json.RawMessage, dryRun bool) (stored, status string, err error) {
	v, err := parseSavedRequest(raw)
	if err != nil {
		return "", "", err
	}
	_, skipped, renamed, stored, err := s.importSavedAs(ctx, []validSavedRequest{v}, dryRun)
	switch {
	case err != nil:
		return "", "", err
	case skipped > 0:
		return v.name, ImportSkipped, nil
	}
	if !dryRun {
		s.changed("library")
	}
	if renamed > 0 {
		return stored, ImportRenamed, nil
	}
	return stored, ImportAdded, nil
}
