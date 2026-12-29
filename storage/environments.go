package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// globalsName is the name of the environment that holds the global
// variables. There is always exactly one, and it can't be deleted.
const globalsName = "Globals"

// Environment is a named set of variables, as sent and returned by the API.
type Environment struct {
	ID     int64      `json:"id"`
	Name   string     `json:"name"`
	Global bool       `json:"global"`
	Vars   []Variable `json:"vars"`
	// Source is SourceAssistant if the assistant made it, or "".
	Source string `json:"source,omitempty"`
	// Headers are sent with the assistant's calls in this environment, on top
	// of the global ones. Only environments made by the assistant have them.
	Headers   []HeaderRow `json:"headers,omitempty"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
}

// Origins of variables in environments of the assistant.
const (
	OriginAssistant = "assistant" // it chose the value
	OriginMixed     = "mixed"     // made from such a value and more
)

// Variable is one variable of an environment. The web form substitutes
// "{{name}}" in requests with its value.
type Variable struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Secret  bool   `json:"secret,omitempty"`
	// Origin says where the value is from, if it is one that the assistant
	// saved. Without it, a server may have sent it.
	Origin string `json:"origin,omitempty"`
}

type validEnvironment struct {
	name   string
	global bool
	vars   []Variable
	// body is the canonical JSON of vars.
	body string
}

func parseEnvironment(raw json.RawMessage) (validEnvironment, error) {
	var in struct {
		Name   string            `json:"name"`
		Global bool              `json:"global"`
		Vars   []json.RawMessage `json:"vars"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return validEnvironment{}, fmt.Errorf("not a valid environment: %v", err)
	}
	v := validEnvironment{name: strings.TrimSpace(in.Name), global: in.Global, vars: []Variable{}}
	if v.name == "" && !v.global {
		return v, fmt.Errorf("name must not be empty")
	}
	seen := map[string]bool{}
	for i, rv := range in.Vars {
		// "enabled" defaults to true, so hand-written files can leave it out
		vr := Variable{Enabled: true}
		if err := json.Unmarshal(rv, &vr); err != nil {
			return v, fmt.Errorf("vars[%d]: %v", i, err)
		}
		vr.Name = strings.TrimSpace(vr.Name)
		if vr.Name == "" {
			return v, fmt.Errorf("vars[%d]: name must not be empty", i)
		}
		if strings.ContainsAny(vr.Name, "{}") {
			return v, fmt.Errorf("vars[%d]: name must not contain { or }", i)
		}
		if seen[vr.Name] {
			return v, fmt.Errorf("vars[%d]: %q is defined twice", i, vr.Name)
		}
		seen[vr.Name] = true
		v.vars = append(v.vars, vr)
	}
	body, err := json.Marshal(v.vars)
	if err != nil {
		return v, err
	}
	v.body = string(body)
	return v, nil
}

const environmentColumns = `id, name, is_global, vars, source, headers, created_at, updated_at`

func scanEnvironment(row interface{ Scan(...any) error }) (Environment, error) {
	var e Environment
	var body, headers string
	if err := row.Scan(&e.ID, &e.Name, &e.Global, &body, &e.Source, &headers, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(body), &e.Vars); err != nil {
		return e, err
	}
	if e.Vars == nil {
		e.Vars = []Variable{}
	}
	return e, json.Unmarshal([]byte(headers), &e.Headers)
}

func (s *Store) getEnvironment(ctx context.Context, id int64) (Environment, error) {
	return scanEnvironment(s.db.QueryRowContext(ctx, `SELECT `+environmentColumns+` FROM environments WHERE id = ?`, id))
}

// isUniqueError reports whether err is a UNIQUE constraint failure.
func isUniqueError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// environmentQuerier is a database or a transaction.
type environmentQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// listEnvironments returns all environments, the globals first.
func listEnvironments(ctx context.Context, q environmentQuerier) ([]Environment, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+environmentColumns+` FROM environments ORDER BY is_global DESC, name, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []Environment{}
	for rows.Next() {
		e, err := scanEnvironment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Store) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	items, err := listEnvironments(r.Context(), s.db)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Store) handleAddEnvironment(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseEnvironment(raw)
	if err == nil && v.global {
		err = fmt.Errorf("there is already a global environment; update it instead")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	t := now()
	res, err := s.db.ExecContext(r.Context(),
		`INSERT INTO environments (name, is_global, vars, created_at, updated_at) VALUES (?, 0, ?, ?, ?)`,
		v.name, v.body, t, t)
	if isUniqueError(err) {
		http.Error(w, fmt.Sprintf("an environment named %q already exists", v.name), http.StatusConflict)
		return
	} else if err != nil {
		dbError(w, err)
		return
	}
	s.changed("settings")
	id, err := res.LastInsertId()
	if err != nil {
		dbError(w, err)
		return
	}
	e, err := s.getEnvironment(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Store) handleUpdateEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseEnvironment(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The global environment keeps its name; others can't become global.
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE environments SET name = CASE WHEN is_global THEN name ELSE ? END, vars = ?, updated_at = ?
		 WHERE id = ? AND (is_global OR ? != '')`,
		v.name, v.body, now(), id, v.name)
	if isUniqueError(err) {
		http.Error(w, fmt.Sprintf("an environment named %q already exists", v.name), http.StatusConflict)
		return
	} else if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, "environment not found", http.StatusNotFound)
		return
	}
	s.changed("settings")
	e, err := s.getEnvironment(r.Context(), id)
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Store) handleDeleteEnvironment(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var global bool
	err := s.db.QueryRowContext(r.Context(), `SELECT is_global FROM environments WHERE id = ?`, id).Scan(&global)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "environment not found", http.StatusNotFound)
		return
	} else if err != nil {
		dbError(w, err)
		return
	}
	if global {
		http.Error(w, "the global variables can't be deleted", http.StatusBadRequest)
		return
	}
	s.deleteByID(w, r, "environments", "environment", "")
	s.changed("settings")
}

// importEnvironments imports environments in one transaction. Other
// environments are imported like saved requests (see importNamed). The
// variables of a global environment are added to the stored globals,
// except those already defined there, which keep their value.
func (s *Store) importEnvironments(ctx context.Context, items []validEnvironment) (importResult, error) {
	res := importResult{Items: []importedItem{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()

	t := now()
	for _, v := range items {
		if v.global {
			g, err := scanEnvironment(tx.QueryRowContext(ctx, `SELECT `+environmentColumns+` FROM environments WHERE is_global`))
			if err != nil {
				return res, err
			}
			have := map[string]bool{}
			for _, vr := range g.Vars {
				have[vr.Name] = true
			}
			added := false
			for _, vr := range v.vars {
				if !have[vr.Name] {
					g.Vars = append(g.Vars, vr)
					added = true
				}
			}
			if added {
				body, err := json.Marshal(g.Vars)
				if err != nil {
					return res, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE environments SET vars = ?, updated_at = ? WHERE id = ?`, string(body), t, g.ID); err != nil {
					return res, err
				}
				res.Imported++
			} else {
				res.Skipped++
			}
			res.Items = append(res.Items, importedItem{ID: g.ID, Name: g.Name, Added: added})
			continue
		}
		rows, err := namedRows(ctx, tx, "environments", "vars", "")
		if err != nil {
			return res, err
		}
		if err := importNamed(rows, v.name, v.body, func(name string) (int64, error) {
			return insertID(ctx, tx,
				`INSERT INTO environments (name, is_global, vars, created_at, updated_at) VALUES (?, 0, ?, ?, ?)`,
				name, v.body, t, t)
		}, &res); err != nil {
			return res, err
		}
	}
	return res, tx.Commit()
}

func (s *Store) handleImportEnvironments(w http.ResponseWriter, r *http.Request) {
	raws, ok := readItems(w, r)
	if !ok {
		return
	}
	items, ok := parseItems(w, raws, parseEnvironment)
	if !ok {
		return
	}
	res, err := s.importEnvironments(r.Context(), items)
	if err != nil {
		dbError(w, err)
		return
	}
	s.changed("settings")
	writeJSON(w, http.StatusOK, res)
}
