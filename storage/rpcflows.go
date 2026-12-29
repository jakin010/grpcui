package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// RPCFlow is a saved RPC flow: steps that call RPCs (or run passkey flows)
// one after another, passing values from responses to later steps through
// variables. The web form defines and runs it; the store checks its
// outline and keeps "flow" as an opaque JSON object.
type RPCFlow struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Flow      json.RawMessage `json:"flow"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

type validRPCFlow struct {
	name, flow string
}

func parseRPCFlow(raw json.RawMessage) (validRPCFlow, error) {
	var in struct {
		Name string          `json:"name"`
		Flow json.RawMessage `json:"flow"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return validRPCFlow{}, fmt.Errorf("not a valid flow: %v", err)
	}
	v := validRPCFlow{name: strings.TrimSpace(in.Name)}
	if v.name == "" {
		return v, fmt.Errorf("name must not be empty")
	}
	var body struct {
		// values made up at the start of each run
		Generate []struct {
			Var    string `json:"var"`
			Value  string `json:"value"`
			SaveTo string `json:"saveTo"`
		} `json:"generate"`
		Steps *[]struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Service string `json:"service"`
			Method  string `json:"method"`
			// an input step asks the user for a value, typed or chosen from
			// a list
			Var      string          `json:"var"`
			Choices  json.RawMessage `json:"choices"`
			Branches []struct {
				When struct {
					Field string `json:"field"`
					Code  string `json:"code"`
					Error bool   `json:"error"`
				} `json:"when"`
				Then struct {
					Goto string `json:"goto"`
					End  string `json:"end"`
				} `json:"then"`
			} `json:"branches"`
			// a passkey step names its passkey flow by id (when stored) or
			// by name (in exported files)
			PasskeyFlowID   int64  `json:"passkeyFlowId"`
			PasskeyFlowName string `json:"passkeyFlow"`
			// an upload step sends the file that the step with this id asks for
			File    string `json:"file"`
			URL     string `json:"url"`
			Headers []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
			HeadersFrom string `json:"headersFrom"`
			Extract     []struct {
				Var    string `json:"var"`
				From   string `json:"from"`
				SaveTo string `json:"saveTo"`
			} `json:"extract"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(in.Flow, &body); err != nil {
		return v, fmt.Errorf("flow must be a JSON object with a steps array: %v", err)
	}
	if body.Steps == nil {
		return v, fmt.Errorf("flow must be a JSON object with a steps array")
	}
	generated := map[string]bool{}
	for i, g := range body.Generate {
		name := strings.TrimSpace(g.Var)
		switch {
		case name == "" || strings.ContainsAny(name, "{} \t\n"):
			return v, fmt.Errorf("generated value %d: var must be a name without spaces or braces", i+1)
		case generated[name]:
			return v, fmt.Errorf("generated value %d: %q is generated twice", i+1, name)
		case strings.TrimSpace(g.Value) == "":
			return v, fmt.Errorf("generated value %d: value must not be empty", i+1)
		}
		generated[name] = true
		switch g.SaveTo {
		case "", "flow", "env", "global":
		default:
			return v, fmt.Errorf(`generated value %d: saveTo must be "flow", "env" or "global"`, i+1)
		}
	}
	ids, choosesFile := map[string]bool{}, map[string]bool{}
	for i, st := range *body.Steps {
		if st.ID == "" {
			continue
		}
		if ids[st.ID] {
			return v, fmt.Errorf("step %d: id %q is used twice", i+1, st.ID)
		}
		ids[st.ID], choosesFile[st.ID] = true, st.Type == "file"
	}
	for i, st := range *body.Steps {
		for j, b := range st.Branches {
			conds := 0
			if strings.TrimSpace(b.When.Field) != "" {
				conds++
			}
			if strings.TrimSpace(b.When.Code) != "" {
				conds++
			}
			if b.When.Error {
				conds++
			}
			if conds != 1 {
				return v, fmt.Errorf("step %d, branch %d: when must have exactly one of field, code or error", i+1, j+1)
			}
			switch {
			case b.Then.Goto != "" && b.Then.End != "":
				return v, fmt.Errorf("step %d, branch %d: then must have goto or end, not both", i+1, j+1)
			case b.Then.Goto != "":
				if !ids[b.Then.Goto] {
					return v, fmt.Errorf("step %d, branch %d: goto names no step", i+1, j+1)
				}
			default:
				switch b.Then.End {
				case "success", "outcome", "fail":
				default:
					return v, fmt.Errorf(`step %d, branch %d: then needs goto, or end "success", "outcome" or "fail"`, i+1, j+1)
				}
			}
		}
		switch st.Type {
		case "input":
			if name := strings.TrimSpace(st.Var); name == "" || strings.ContainsAny(name, "{} \t\n") {
				return v, fmt.Errorf("step %d: var must be a name without spaces or braces", i+1)
			}
			if len(st.Choices) > 0 && string(st.Choices) != "null" {
				var c struct {
					From string `json:"from"`
				}
				if err := json.Unmarshal(st.Choices, &c); err != nil || strings.TrimSpace(c.From) == "" {
					return v, fmt.Errorf("step %d: choices must be an object with from", i+1)
				}
			}
		case "rpc":
			if strings.TrimSpace(st.Service) == "" || strings.TrimSpace(st.Method) == "" {
				return v, fmt.Errorf("step %d: service and method must not be empty", i+1)
			}
		case "passkey":
			if st.PasskeyFlowID <= 0 && strings.TrimSpace(st.PasskeyFlowName) == "" {
				return v, fmt.Errorf("step %d: passkeyFlowId or passkeyFlow is required", i+1)
			}
		case "file":
			if st.ID == "" {
				return v, fmt.Errorf("step %d: a file step needs an id", i+1)
			}
		case "upload":
			switch {
			case !choosesFile[st.File]:
				return v, fmt.Errorf(`step %d: file must be the id of a step of type "file"`, i+1)
			case strings.TrimSpace(st.URL) == "":
				return v, fmt.Errorf("step %d: url must not be empty", i+1)
			case st.Method != "" && st.Method != "PUT" && st.Method != "POST":
				return v, fmt.Errorf(`step %d: method must be "PUT" or "POST"`, i+1)
			}
		default:
			return v, fmt.Errorf(`step %d: type must be "rpc", "passkey", "input", "file" or "upload"`, i+1)
		}
		for j, ex := range st.Extract {
			if strings.TrimSpace(ex.Var) == "" {
				return v, fmt.Errorf("step %d, extract %d: var must not be empty", i+1, j+1)
			}
			switch ex.From {
			case "", "response", "header", "trailer":
			default:
				return v, fmt.Errorf(`step %d, extract %d: from must be "response", "header" or "trailer"`, i+1, j+1)
			}
			switch ex.SaveTo {
			case "", "flow", "env", "global":
			default:
				return v, fmt.Errorf(`step %d, extract %d: saveTo must be "flow", "env" or "global"`, i+1, j+1)
			}
		}
	}
	canon, err := canonicalJSON(in.Flow)
	if err != nil {
		return v, err
	}
	v.flow = string(canon)
	return v, nil
}

const rpcFlowColumns = `id, name, flow, created_at, updated_at`

func scanRPCFlow(row interface{ Scan(...any) error }) (RPCFlow, error) {
	var f RPCFlow
	var body string
	err := row.Scan(&f.ID, &f.Name, &body, &f.CreatedAt, &f.UpdatedAt)
	f.Flow = json.RawMessage(body)
	return f, err
}

func (s *Store) getRPCFlow(ctx context.Context, id int64) (RPCFlow, error) {
	return scanRPCFlow(s.db.QueryRowContext(ctx, `SELECT `+rpcFlowColumns+` FROM rpc_flows WHERE id = ?`, id))
}

func listRPCFlows(ctx context.Context, q querier) ([]RPCFlow, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+rpcFlowColumns+` FROM rpc_flows ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []RPCFlow{}
	for rows.Next() {
		f, err := scanRPCFlow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (s *Store) handleListRPCFlows(w http.ResponseWriter, r *http.Request) {
	items, err := listRPCFlows(r.Context(), s.db)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Store) handleAddRPCFlow(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseRPCFlow(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t := now()
	res, err := s.db.ExecContext(r.Context(),
		`INSERT INTO rpc_flows (name, flow, created_at, updated_at) VALUES (?, ?, ?, ?)`, v.name, v.flow, t, t)
	if err != nil {
		dbError(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		dbError(w, err)
		return
	}
	f, err := s.getRPCFlow(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Store) handleUpdateRPCFlow(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseRPCFlow(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE rpc_flows SET name = ?, flow = ?, updated_at = ? WHERE id = ?`, v.name, v.flow, now(), id)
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
	f, err := s.getRPCFlow(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Store) handleDeleteRPCFlow(w http.ResponseWriter, r *http.Request) {
	s.deleteByID(w, r, "rpc_flows", "flow", "")
}

func (s *Store) handleImportRPCFlows(w http.ResponseWriter, r *http.Request) {
	raws, ok := readItems(w, r)
	if !ok {
		return
	}
	items, ok := parseItems(w, raws, parseRPCFlow)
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
			rows, err := namedRows(ctx, tx, "rpc_flows", "flow", "")
			if err != nil {
				return err
			}
			if err := importNamed(rows, v.name, v.flow, func(name string) (int64, error) {
				return insertID(ctx, tx,
					`INSERT INTO rpc_flows (name, flow, created_at, updated_at) VALUES (?, ?, ?, ?)`, name, v.flow, t, t)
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
