// Package sqlite keeps the marks of this PC's Inbox rows in the hub's
// database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the inbox.Repository over the hub's database.
type Repository struct{ db *sql.DB }

var _ inbox.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// Marks implements inbox.Repository.
func (r *Repository) Marks(ctx context.Context) (out map[string]inbox.Mark, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, read, done, later FROM inbox_marks")
	if err != nil {
		return nil, errorx.Wrap(err, "list the Inbox's marks")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	out = map[string]inbox.Mark{}
	for rows.Next() {
		var (
			id    string
			m     inbox.Mark
			later int64
		)
		if err := rows.Scan(&id, &m.Read, &m.Done, &later); err != nil {
			return nil, errorx.Wrap(err, "list the Inbox's marks")
		}
		if later != 0 {
			m.Later = time.Unix(0, later).UTC()
		}
		out[id] = m
	}
	return out, rows.Err()
}

// Keep implements inbox.Repository.
func (r *Repository) Keep(ctx context.Context, id string, m inbox.Mark) error {
	var later int64
	if !m.Later.IsZero() {
		later = m.Later.UnixNano()
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO inbox_marks (id, read, done, later) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET read = excluded.read, done = excluded.done, later = excluded.later`,
		id, m.Read, m.Done, later)
	if err != nil {
		return errorx.Wrap(err, "keep a mark of the Inbox")
	}
	return nil
}

// Waited implements inbox.Repository.
func (r *Repository) Waited(ctx context.Context) (out []inbox.Waited, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, source, kind, of_id, bot, at, ended FROM inbox_waiting")
	if err != nil {
		return nil, errorx.Wrap(err, "list what waited in the Inbox")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var (
			w         inbox.Waited
			at, ended int64
		)
		if err := rows.Scan(&w.ID, &w.Source, &w.Kind, &w.Of, &w.Bot, &at, &ended); err != nil {
			return nil, errorx.Wrap(err, "list what waited in the Inbox")
		}
		w.At = time.Unix(0, at).UTC()
		if ended != 0 {
			w.Ended = time.Unix(0, ended).UTC()
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// KeepWaited implements inbox.Repository.
func (r *Repository) KeepWaited(ctx context.Context, w inbox.Waited) error {
	var ended int64
	if !w.Ended.IsZero() {
		ended = w.Ended.UnixNano()
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO inbox_waiting (id, source, kind, of_id, bot, at, ended)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET at = excluded.at, ended = excluded.ended`,
		w.ID, w.Source, w.Kind, w.Of, w.Bot, w.At.UnixNano(), ended)
	if err != nil {
		return errorx.Wrap(err, "keep what waits in the Inbox")
	}
	return nil
}

// ForgetWaited implements inbox.Repository.
func (r *Repository) ForgetWaited(ctx context.Context, t time.Time) error {
	for _, q := range []string{
		"DELETE FROM inbox_marks WHERE id IN (SELECT id FROM inbox_waiting WHERE ended != 0 AND ended < ?)",
		"DELETE FROM inbox_waiting WHERE ended != 0 AND ended < ?",
	} {
		if _, err := r.db.ExecContext(ctx, q, t.UnixNano()); err != nil {
			return errorx.Wrap(err, "forget what waited in the Inbox")
		}
	}
	return nil
}
