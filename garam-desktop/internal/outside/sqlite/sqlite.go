// Package sqlite keeps the confined Bots of requests from outside in
// the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/outside"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the outside.Repository over the hub's database.
type Repository struct{ db *sql.DB }

var _ outside.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

const columns = "message, name, bot, given_at"

func scan(s interface{ Scan(...any) error }) (outside.Record, error) {
	var (
		r     outside.Record
		given int64
	)
	if err := s.Scan(&r.Message, &r.Name, &r.Bot, &given); err != nil {
		return outside.Record{}, err
	}
	if given != 0 {
		r.GivenAt = time.Unix(0, given).UTC()
	}
	return r, nil
}

// Bot implements outside.Repository.
func (r *Repository) Bot(ctx context.Context, message string) (outside.Record, bool, error) {
	return r.one(ctx, "SELECT "+columns+" FROM outside_bots WHERE message = ?", message)
}

// Named implements outside.Repository.
func (r *Repository) Named(ctx context.Context, name string) (outside.Record, bool, error) {
	return r.one(ctx, "SELECT "+columns+" FROM outside_bots WHERE name = ?", name)
}

func (r *Repository) one(ctx context.Context, query, key string) (outside.Record, bool, error) {
	record, err := scan(r.db.QueryRowContext(ctx, query, key))
	if errors.Is(err, sql.ErrNoRows) {
		return outside.Record{}, false, nil
	}
	if err != nil {
		return outside.Record{}, false, errorx.Wrap(err, "read a confined Bot")
	}
	return record, true, nil
}

// All implements outside.Repository.
func (r *Repository) All(ctx context.Context) (all []outside.Record, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM outside_bots ORDER BY name")
	if err != nil {
		return nil, errorx.Wrap(err, "list the confined Bots")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		record, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the confined Bots")
		}
		all = append(all, record)
	}
	return all, rows.Err()
}

// Add implements outside.Repository.
func (r *Repository) Add(ctx context.Context, record outside.Record) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO outside_bots (message, name, bot) VALUES (?, ?, ?)",
		record.Message, record.Name, record.Bot)
	return errorx.Wrap(err, "keep a confined Bot")
}

// Given implements outside.Repository.
func (r *Repository) Given(ctx context.Context, message string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, "UPDATE outside_bots SET given_at = ? WHERE message = ?", at.UnixNano(), message)
	return errorx.Wrap(err, "keep when a confined Bot was given its message")
}

// Remove implements outside.Repository.
func (r *Repository) Remove(ctx context.Context, message string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM outside_bots WHERE message = ?", message)
	return errorx.Wrap(err, "forget a confined Bot")
}
