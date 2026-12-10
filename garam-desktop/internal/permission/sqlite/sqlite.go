// Package sqlite keeps grants and settings in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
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

// Settings implements permission.Repository.
func (r *Repository) Settings(ctx context.Context) (permission.Settings, error) {
	var s permission.Settings
	if err := r.db.QueryRowContext(ctx,
		"SELECT bot_to_bot, mails_per_hour, wake_depth, wakes FROM settings WHERE id = 1").
		Scan(&s.BotToBot, &s.MailsPerHour, &s.WakeDepth, &s.Wakes); err != nil {
		return permission.Settings{}, fmt.Errorf("read the settings: %w", err)
	}
	return s, nil
}

// SetSettings implements permission.Repository.
func (r *Repository) SetSettings(ctx context.Context, s permission.Settings) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE settings SET bot_to_bot = ?, mails_per_hour = ?, wake_depth = ?, wakes = ? WHERE id = 1",
		s.BotToBot, s.MailsPerHour, s.WakeDepth, s.Wakes); err != nil {
		return fmt.Errorf("keep the settings: %w", err)
	}
	return nil
}
