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
