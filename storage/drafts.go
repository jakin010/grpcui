package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// maxDraftsPerTarget is how many drafts the store keeps for each target.
// The least recently changed ones are removed when new ones are added.
const maxDraftsPerTarget = 500

// draft is the unsent state of one method's request form.
type draft struct {
	Service   string          `json:"service"`
	Method    string          `json:"method"`
	Draft     json.RawMessage `json:"draft"`
	UpdatedAt string          `json:"updatedAt"`
}

type validDraft struct {
	target, service, method, draft string
}

func parseDraft(raw json.RawMessage) (validDraft, error) {
	var in struct {
		Target  string          `json:"target"`
		Service string          `json:"service"`
		Method  string          `json:"method"`
		Draft   json.RawMessage `json:"draft"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return validDraft{}, fmt.Errorf("not a valid draft: %v", err)
	}
	v := validDraft{target: in.Target, service: strings.TrimSpace(in.Service), method: strings.TrimSpace(in.Method)}
	switch {
	case v.target == "":
		return v, fmt.Errorf("target must not be empty")
	case v.service == "":
		return v, fmt.Errorf("service must not be empty")
	case v.method == "":
		return v, fmt.Errorf("method must not be empty")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(in.Draft, &obj); err != nil || obj == nil {
		return v, fmt.Errorf("draft must be a JSON object")
	}
	canon, err := canonicalJSON(in.Draft)
	if err != nil {
		return v, err
	}
	v.draft = string(canon)
	return v, nil
}

func (s *Store) putDraft(ctx context.Context, v validDraft) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO drafts (target, service, method, draft, updated_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (target, service, method) DO UPDATE SET draft = excluded.draft, updated_at = excluded.updated_at`,
		v.target, v.service, v.method, v.draft, time.Now().UTC().Format(sortableTimeLayout)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM drafts WHERE target = ? AND rowid NOT IN (
			SELECT rowid FROM drafts WHERE target = ? ORDER BY updated_at DESC, rowid DESC LIMIT ?)`,
		v.target, v.target, maxDraftsPerTarget); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) handleListDrafts(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	if target == "" {
		http.Error(w, "missing target", http.StatusBadRequest)
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT service, method, draft, updated_at FROM drafts WHERE target = ? ORDER BY service, method`, target)
	if err != nil {
		dbError(w, err)
		return
	}
	defer func() { _ = rows.Close() }()
	items := []draft{}
	for rows.Next() {
		var d draft
		var body string
		if err := rows.Scan(&d.Service, &d.Method, &body, &d.UpdatedAt); err != nil {
			dbError(w, err)
			return
		}
		d.Draft = json.RawMessage(body)
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Store) handlePutDraft(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !readJSON(w, r, &raw) {
		return
	}
	v, err := parseDraft(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.putDraft(r.Context(), v); err != nil {
		dbError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Store) handleDeleteDraft(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target, service, method := q.Get("target"), q.Get("service"), q.Get("method")
	if target == "" || service == "" || method == "" {
		http.Error(w, "target, service and method are required", http.StatusBadRequest)
		return
	}
	if _, err := s.db.ExecContext(r.Context(),
		`DELETE FROM drafts WHERE target = ? AND service = ? AND method = ?`, target, service, method); err != nil {
		dbError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
