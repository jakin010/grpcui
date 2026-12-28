package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// Permission lets the assistant call a method without asking, on one server
// and in one environment.
type Permission struct {
	ID            int64  `json:"id"`
	Target        string `json:"target"`
	EnvironmentID int64  `json:"environmentId"` // 0 for none
	Environment   string `json:"environment"`
	Service       string `json:"service"`
	Method        string `json:"method"`
	// ShowValues says whether the assistant may see the values in responses.
	ShowValues bool `json:"showValues"`
	// Uses are the things beyond a plain request body that are allowed, such
	// as a secret in a certain field (see the mcpserver package), sorted.
	Uses      []string `json:"uses"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

// ErrEnvironmentChanged is returned by Store.Allow when the permission's
// environment no longer has the name the user saw.
var ErrEnvironmentChanged = errors.New("the environment was renamed or deleted")

const permissionQuery = `SELECT p.id, p.target, p.environment_id, coalesce(e.name, ''), p.service, p.method,
	p.show_values, p.uses, p.created_at, p.updated_at
	FROM assistant_permissions p LEFT JOIN environments e ON e.id = p.environment_id
	WHERE p.target = ? `

func scanPermission(row interface{ Scan(...any) error }) (Permission, error) {
	var p Permission
	var uses string
	if err := row.Scan(&p.ID, &p.Target, &p.EnvironmentID, &p.Environment, &p.Service, &p.Method,
		&p.ShowValues, &uses, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return p, err
	}
	err := json.Unmarshal([]byte(uses), &p.Uses)
	return p, err
}

func listPermissions(ctx context.Context, q environmentQuerier, target string) ([]Permission, error) {
	rows, err := q.QueryContext(ctx, permissionQuery+`ORDER BY coalesce(e.name, ''), p.service, p.method`, target)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Permission{}
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Permissions returns the permissions for a server, those of all
// environments.
func (s *Store) Permissions(ctx context.Context, target string) ([]Permission, error) {
	return listPermissions(ctx, s.db, target)
}

// Allow stores a permission and returns it. If there is already one for the
// same server, environment and method, p's uses are added to it and its
// ShowValues is replaced. It returns ErrEnvironmentChanged if the environment
// with p.EnvironmentID isn't named p.Environment.
func (s *Store) Allow(ctx context.Context, p Permission) (Permission, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if p.EnvironmentID != 0 || p.Environment != "" {
			var name string
			err := tx.QueryRowContext(ctx, `SELECT name FROM environments WHERE id = ? AND NOT is_global`, p.EnvironmentID).Scan(&name)
			if errors.Is(err, sql.ErrNoRows) || err == nil && name != p.Environment {
				return ErrEnvironmentChanged
			} else if err != nil {
				return err
			}
		}
		const same = `AND p.environment_id = ? AND p.service = ? AND p.method = ?`
		uses := slices.Clone(p.Uses)
		old, err := scanPermission(tx.QueryRowContext(ctx, permissionQuery+same, p.Target, p.EnvironmentID, p.Service, p.Method))
		if err == nil {
			uses = append(uses, old.Uses...)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		slices.Sort(uses)
		uses = slices.Compact(uses)
		if uses == nil {
			uses = []string{}
		}
		body, err := json.Marshal(uses)
		if err != nil {
			return err
		}
		t := now()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO assistant_permissions (target, environment_id, service, method, show_values, uses, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (target, environment_id, service, method)
			 DO UPDATE SET show_values = excluded.show_values, uses = excluded.uses, updated_at = excluded.updated_at`,
			p.Target, p.EnvironmentID, p.Service, p.Method, p.ShowValues, string(body), t, t); err != nil {
			return err
		}
		p, err = scanPermission(tx.QueryRowContext(ctx, permissionQuery+same, p.Target, p.EnvironmentID, p.Service, p.Method))
		return err
	})
	return p, err
}

// SetShowValues changes a permission's ShowValues. It returns false if the
// server has no permission with that id.
func (s *Store) SetShowValues(ctx context.Context, target string, id int64, show bool) (bool, error) {
	return s.changeOne(ctx, `UPDATE assistant_permissions SET show_values = ?, updated_at = ? WHERE target = ? AND id = ?`,
		show, now(), target, id)
}

// RemovePermission removes a permission. It returns false if the server has
// none with that id.
func (s *Store) RemovePermission(ctx context.Context, target string, id int64) (bool, error) {
	return s.changeOne(ctx, `DELETE FROM assistant_permissions WHERE target = ? AND id = ?`, target, id)
}

func (s *Store) changeOne(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
