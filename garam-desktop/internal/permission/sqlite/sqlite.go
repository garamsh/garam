// Package sqlite keeps grants and settings in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// Repository is the permission.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ permission.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// AddGrant implements permission.Repository.
func (r *Repository) AddGrant(ctx context.Context, g permission.Grant) error {
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO grants (principal, action, resource) VALUES (?, ?, ?) ON CONFLICT DO NOTHING",
		g.Principal, g.Action, g.Resource); err != nil {
		return fmt.Errorf("keep the grant of %s to %q: %w", g.Action, g.Principal, err)
	}
	return nil
}

// Granted implements permission.Repository.
func (r *Repository) Granted(ctx context.Context, g permission.Grant) (bool, error) {
	var granted bool
	if err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM grants WHERE principal = ? AND action = ? AND resource = ?)",
		g.Principal, g.Action, g.Resource).Scan(&granted); err != nil {
		return false, fmt.Errorf("read the grant of %s to %q: %w", g.Action, g.Principal, err)
	}
	return granted, nil
}

// RemoveGrant implements permission.Repository.
func (r *Repository) RemoveGrant(ctx context.Context, g permission.Grant) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM grants WHERE principal = ? AND action = ? AND resource = ?",
		g.Principal, g.Action, g.Resource); err != nil {
		return fmt.Errorf("remove the grant of %s to %q: %w", g.Action, g.Principal, err)
	}
	return nil
}

// RemoveGrantsOn implements permission.Repository.
func (r *Repository) RemoveGrantsOn(ctx context.Context, action permission.Action, resource string) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM grants WHERE action = ? AND resource = ?", action, resource); err != nil {
		return fmt.Errorf("remove the grants of %s on %q: %w", action, resource, err)
	}
	return nil
}

// SetAsks implements permission.Repository.
func (r *Repository) SetAsks(ctx context.Context, g permission.Grant, asks bool) error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE grants SET asks = ? WHERE principal = ? AND action = ? AND resource = ?",
		asks, g.Principal, g.Action, g.Resource)
	if err != nil {
		return fmt.Errorf("set whether %q asks first for %q: %w", g.Principal, g.Resource, err)
	}
	set, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("set whether %q asks first for %q: %w", g.Principal, g.Resource, err)
	}
	if set == 0 {
		return permission.ErrNotGiven
	}
	return nil
}

// Principals implements permission.Repository.
func (r *Repository) Principals(
	ctx context.Context, action permission.Action, resource string,
) ([]string, error) {
	return r.holders(ctx,
		"SELECT principal FROM grants WHERE action = ? AND resource = ? ORDER BY principal", action, resource)
}

// Asking implements permission.Repository.
func (r *Repository) Asking(
	ctx context.Context, action permission.Action, resource string,
) ([]string, error) {
	return r.holders(ctx,
		"SELECT principal FROM grants WHERE action = ? AND resource = ? AND asks = 1 ORDER BY principal",
		action, resource)
}

func (r *Repository) holders(
	ctx context.Context, query string, action permission.Action, resource string,
) (_ []string, err error) {
	rows, err := r.db.QueryContext(ctx, query, action, resource)
	if err != nil {
		return nil, fmt.Errorf("read the grants of %s on %q: %w", action, resource, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	principals := []string{}
	for rows.Next() {
		var principal string
		if err := rows.Scan(&principal); err != nil {
			return nil, fmt.Errorf("read a grant of %s on %q: %w", action, resource, err)
		}
		principals = append(principals, principal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the grants of %s on %q: %w", action, resource, err)
	}
	return principals, nil
}

// Settings implements permission.Repository.
func (r *Repository) Settings(ctx context.Context) (permission.Settings, error) {
	var s permission.Settings
	if err := r.db.QueryRowContext(ctx,
		"SELECT mails_per_hour, wake_depth, wakes FROM settings WHERE id = 1").
		Scan(&s.MailsPerHour, &s.WakeDepth, &s.Wakes); err != nil {
		return permission.Settings{}, fmt.Errorf("read the settings: %w", err)
	}
	return s, nil
}

// SetSettings implements permission.Repository.
func (r *Repository) SetSettings(ctx context.Context, s permission.Settings) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE settings SET mails_per_hour = ?, wake_depth = ?, wakes = ? WHERE id = 1",
		s.MailsPerHour, s.WakeDepth, s.Wakes); err != nil {
		return fmt.Errorf("keep the settings: %w", err)
	}
	return nil
}
