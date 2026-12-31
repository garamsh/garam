// Package sqlite keeps the stopped bots in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/stopped"
)

// Repository implements stopped.Repository.
type Repository struct{ db *sql.DB }

// New returns the repository over db.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// Keep implements stopped.Repository.
func (r *Repository) Keep(ctx context.Context, bots []stopped.Bot) error {
	for _, b := range bots {
		if _, err := r.db.ExecContext(ctx,
			"INSERT INTO stopped_bots (bot, seat) VALUES (?, ?) ON CONFLICT (bot) DO UPDATE SET seat = excluded.seat",
			b.Name, b.Seat); err != nil {
			return fmt.Errorf("keep a stopped bot: %w", err)
		}
	}
	return nil
}

// List implements stopped.Repository.
func (r *Repository) List(ctx context.Context) ([]stopped.Bot, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT bot, seat FROM stopped_bots ORDER BY bot")
	if err != nil {
		return nil, fmt.Errorf("list the stopped bots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var all []stopped.Bot
	for rows.Next() {
		var b stopped.Bot
		if err := rows.Scan(&b.Name, &b.Seat); err != nil {
			return nil, fmt.Errorf("read a stopped bot: %w", err)
		}
		all = append(all, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the stopped bots: %w", err)
	}
	return all, nil
}

// Forget implements stopped.Repository.
func (r *Repository) Forget(ctx context.Context, name string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM stopped_bots WHERE bot = ?", name); err != nil {
		return fmt.Errorf("forget a stopped bot: %w", err)
	}
	return nil
}
