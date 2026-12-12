// Package sqlite keeps the bots' access records in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the botaccess.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ botaccess.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = "id, bot, subject, actor, target, opened_at, sent_at"

// Latest implements botaccess.Repository.
func (r *Repository) Latest(ctx context.Context, bot, actor string, target botaccess.Target) (botaccess.Entry, bool, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM bot_access WHERE bot = ? AND actor = ? AND target = ? "+
		"ORDER BY seq DESC LIMIT 1", bot, actor, string(target))
	e, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return botaccess.Entry{}, false, nil
	}
	if err != nil {
		return botaccess.Entry{}, false, errorx.Wrap(err, "read the bot's record")
	}
	return e, true, nil
}

// Add implements botaccess.Repository.
func (r *Repository) Add(ctx context.Context, e botaccess.Entry) error {
	var sent any
	if !e.Sent.IsZero() {
		sent = e.Sent.UnixNano()
	}
	_, err := r.db.ExecContext(ctx, "INSERT INTO bot_access ("+columns+") VALUES (?, ?, ?, ?, ?, ?, ?)",
		e.ID, e.Bot, string(e.Subject), e.Actor, string(e.Target), e.OpenedAt.UnixNano(), sent)
	if err != nil {
		return errorx.Wrap(err, "write the bot's record")
	}
	return nil
}

// Unsent implements botaccess.Repository.
func (r *Repository) Unsent(ctx context.Context, limit int) ([]botaccess.Entry, error) {
	return r.list(ctx, "SELECT "+columns+" FROM bot_access WHERE sent_at IS NULL ORDER BY seq LIMIT ?", limit)
}

// Sent implements botaccess.Repository.
func (r *Repository) Sent(ctx context.Context, id string, at time.Time) error {
	_, err := r.db.ExecContext(ctx, "UPDATE bot_access SET sent_at = ? WHERE id = ? AND sent_at IS NULL", at.UnixNano(), id)
	if err != nil {
		return errorx.Wrap(err, "mark the entry told")
	}
	return nil
}

// Record implements botaccess.Repository.
func (r *Repository) Record(ctx context.Context, bot string, limit int) ([]botaccess.Entry, error) {
	return r.list(ctx, "SELECT "+columns+" FROM bot_access WHERE bot = ? ORDER BY seq DESC LIMIT ?", bot, limit)
}

func (r *Repository) list(ctx context.Context, query string, args ...any) (all []botaccess.Entry, err error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errorx.Wrap(err, "read the bot's record")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "read the bot's record")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (botaccess.Entry, error) {
	var (
		e        botaccess.Entry
		subject  string
		target   string
		opened   int64
		sentNano sql.NullInt64
	)
	if err := s.Scan(&e.ID, &e.Bot, &subject, &e.Actor, &target, &opened, &sentNano); err != nil {
		return botaccess.Entry{}, err
	}
	e.Subject, e.Target = botaccess.Subject(subject), botaccess.Target(target)
	e.OpenedAt = time.Unix(0, opened).UTC()
	if sentNano.Valid {
		e.Sent = time.Unix(0, sentNano.Int64).UTC()
	}
	return e, nil
}
