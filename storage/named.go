package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
)

// importedItem says what an import did with one item: the id and name of
// the stored row it now matches, and whether it was added.
type importedItem struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Added bool   `json:"added"`
}

// importResult is the response of the import endpoints of named documents
// (passkey flows, RPC flows and environments). Items has one entry per
// imported item, in order, so that clients can relink references to them.
type importResult struct {
	Imported int            `json:"imported"`
	Skipped  int            `json:"skipped"`
	Renamed  int            `json:"renamed"`
	Items    []importedItem `json:"items"`
}

// namedRow is a stored row of a table of named documents.
type namedRow struct {
	id         int64
	name, body string
}

// namedRows returns the id, name and the given body column of every row of
// table matching where (which may be empty).
func namedRows(ctx context.Context, tx *sql.Tx, table, bodyCol, where string, args ...any) ([]namedRow, error) {
	query := `SELECT id, name, ` + bodyCol + ` FROM ` + table
	if where != "" {
		query += ` WHERE ` + where
	}
	rows, err := tx.QueryContext(ctx, query+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []namedRow
	for rows.Next() {
		var r namedRow
		if err := rows.Scan(&r.id, &r.name, &r.body); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// importNamed imports one named document, like importSaved does for saved
// requests: if a row (of rows) with the same body is stored under name, or
// a numbered name an import made from it, the item is skipped and that row
// returned. Otherwise insert is called with the first free name. The caller
// passes the rows the import's transaction sees.
func importNamed(rows []namedRow, name, body string, insert func(name string) (int64, error), res *importResult) error {
	same := map[string]bool{}
	names := map[string]bool{}
	for _, r := range rows {
		names[r.name] = true
		if r.body == body {
			same[r.name] = true
		}
	}
	if isStoredAs(name, same) {
		for _, r := range rows {
			if r.body == body && isStoredAs(name, map[string]bool{r.name: true}) {
				res.Skipped++
				res.Items = append(res.Items, importedItem{ID: r.id, Name: r.name})
				return nil
			}
		}
	}
	stored := name
	if names[stored] {
		for n := 2; ; n++ {
			if stored = numberedName(name, n); !names[stored] {
				break
			}
		}
		res.Renamed++
	}
	id, err := insert(stored)
	if err != nil {
		return err
	}
	res.Imported++
	res.Items = append(res.Items, importedItem{ID: id, Name: stored, Added: true})
	return nil
}

// readItems reads an import body: {"items":[...]} or a bare array. It
// writes an error and returns false if it is neither.
func readItems(w http.ResponseWriter, r *http.Request) ([]json.RawMessage, bool) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return nil, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
			return nil, false
		}
		return items, true
	}
	var body struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &body); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return nil, false
	}
	if body.Items == nil {
		http.Error(w, "missing items", http.StatusBadRequest)
		return nil, false
	}
	return body.Items, true
}

// parseItems checks every item with parse. It writes an error naming the
// first bad item and returns false if any is invalid.
func parseItems[T any](w http.ResponseWriter, raws []json.RawMessage, parse func(json.RawMessage) (T, error)) ([]T, bool) {
	out := make([]T, len(raws))
	for i, raw := range raws {
		v, err := parse(raw)
		if err != nil {
			http.Error(w, fmt.Sprintf("item %d: %v", i, err), http.StatusBadRequest)
			return nil, false
		}
		out[i] = v
	}
	return out, true
}

// insertID runs an INSERT in tx and returns the new row's id.
func insertID(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// deleteByID deletes the row with the request's {id} from table, writing
// 204, or 404 with "<what> not found".
func (s *Store) deleteByID(w http.ResponseWriter, r *http.Request, table, what, extraWhere string) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(), `DELETE FROM `+table+` WHERE id = ?`+extraWhere, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		dbError(w, err)
		return
	} else if n == 0 {
		http.Error(w, what+" not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
