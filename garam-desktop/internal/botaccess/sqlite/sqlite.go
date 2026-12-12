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

const columns = "id, bot, subject, actor, target, opened_at, delivery, sent_at, opens"

// Add implements botaccess.Repository.
func (r *Repository) Add(ctx context.Context, e botaccess.Entry) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO bot_access ("+columns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		e.ID, e.Bot, string(e.Subject), e.Actor, string(e.Target), e.OpenedAt.UnixNano(), string(e.Delivery), nano(e.Sent), max(e.Opens, 1))
	if err != nil {
		return errorx.Wrap(err, "write the bot's record")
	}
	return nil
}

func nano(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixNano()
}

// Fold implements botaccess.Repository.
func (r *Repository) Fold(ctx context.Context, bot, actor string, target botaccess.Target, since time.Time) (bool, error) {
	done, err := r.db.ExecContext(ctx, "UPDATE bot_access SET opens = opens + 1 WHERE seq = (SELECT MAX(seq) FROM bot_access "+
		"WHERE bot = ? AND actor = ? AND target = ? AND delivery = 'waiting' AND opened_at >= ?)",
		bot, actor, string(target), since.UnixNano())
	if err != nil {
		return false, errorx.Wrap(err, "fold the open into the waiting entry")
	}
	n, err := done.RowsAffected()
	return n > 0, errorx.Wrap(err, "fold the open into the waiting entry")
}

// Waiting implements botaccess.Repository.
func (r *Repository) Waiting(ctx context.Context, bot string, limit int) ([]botaccess.Entry, error) {
	return r.list(ctx, "SELECT "+columns+" FROM bot_access WHERE bot = ? AND delivery = 'waiting' ORDER BY seq LIMIT ?", bot, limit)
}

// Bots implements botaccess.Repository.
func (r *Repository) Bots(ctx context.Context) (bots []string, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT bot FROM bot_access WHERE delivery = 'waiting' ORDER BY bot")
	if err != nil {
		return nil, errorx.Wrap(err, "read the bots with entries waiting")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var bot string
		if err := rows.Scan(&bot); err != nil {
			return nil, errorx.Wrap(err, "read the bots with entries waiting")
		}
		bots = append(bots, bot)
	}
	return bots, rows.Err()
}

// LastTold implements botaccess.Repository.
func (r *Repository) LastTold(ctx context.Context, bot, actor string, target botaccess.Target) (time.Time, bool, error) {
	var opened int64
	err := r.db.QueryRowContext(ctx, "SELECT opened_at FROM bot_access WHERE bot = ? AND actor = ? AND target = ? "+
		"AND delivery = 'told' ORDER BY seq DESC LIMIT 1", bot, actor, string(target)).Scan(&opened)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, errorx.Wrap(err, "read the bot's record")
	}
	return time.Unix(0, opened).UTC(), true, nil
}

// Settle implements botaccess.Repository.
func (r *Repository) Settle(ctx context.Context, id string, delivery botaccess.Delivery, at time.Time) error {
	_, err := r.db.ExecContext(ctx, "UPDATE bot_access SET delivery = ?, sent_at = ? WHERE id = ? AND delivery = 'waiting'",
		string(delivery), at.UnixNano(), id)
	if err != nil {
		return errorx.Wrap(err, "settle the entry")
	}
	return nil
}

// SettleAll implements botaccess.Repository.
func (r *Repository) SettleAll(ctx context.Context, bot string, delivery botaccess.Delivery, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "settle the bot's entries")
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "UPDATE bot_access SET delivery = ?, sent_at = ? WHERE bot = ? AND delivery = 'waiting'",
		string(delivery), at.UnixNano(), bot); err != nil {
		return errorx.Wrap(err, "settle the bot's entries")
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM bot_trace WHERE bot = ?", bot); err != nil {
		return errorx.Wrap(err, "settle the bot's entries")
	}
	return errorx.Wrap(tx.Commit(), "settle the bot's entries")
}

// Record implements botaccess.Repository.
func (r *Repository) Record(ctx context.Context, bot string, limit int) ([]botaccess.Entry, error) {
	return r.list(ctx, "SELECT "+columns+" FROM bot_access WHERE bot = ? ORDER BY seq DESC LIMIT ?", bot, limit)
}

// Queue implements botaccess.Repository.
func (r *Repository) Queue(ctx context.Context, bot string) (botaccess.Queue, error) {
	var q botaccess.Queue
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM bot_access WHERE bot = ? AND delivery = 'waiting'", bot).
		Scan(&q.Waiting); err != nil {
		return botaccess.Queue{}, errorx.Wrap(err, "read the bot's queue")
	}
	var next, since int64
	err := r.db.QueryRowContext(ctx, "SELECT failures, next_at, since, error FROM bot_trace WHERE bot = ?", bot).
		Scan(&q.Failures, &next, &since, &q.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return q, nil
	}
	if err != nil {
		return botaccess.Queue{}, errorx.Wrap(err, "read the bot's queue")
	}
	q.Next, q.Since = time.Unix(0, next).UTC(), time.Unix(0, since).UTC()
	return q, nil
}

// Failed implements botaccess.Repository.
func (r *Repository) Failed(ctx context.Context, bot string, at, next time.Time, reason string) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO bot_trace (bot, failures, next_at, since, error) VALUES (?, 1, ?, ?, ?) "+
		"ON CONFLICT (bot) DO UPDATE SET failures = failures + 1, next_at = excluded.next_at, error = excluded.error",
		bot, next.UnixNano(), at.UnixNano(), reason)
	if err != nil {
		return errorx.Wrap(err, "keep the failed send")
	}
	return nil
}

// Succeeded implements botaccess.Repository.
func (r *Repository) Succeeded(ctx context.Context, bot string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM bot_trace WHERE bot = ?", bot)
	return errorx.Wrap(err, "forget the failed sends")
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

func scan(rows *sql.Rows) (botaccess.Entry, error) {
	var (
		e        botaccess.Entry
		subject  string
		target   string
		delivery string
		opened   int64
		sentNano sql.NullInt64
	)
	if err := rows.Scan(&e.ID, &e.Bot, &subject, &e.Actor, &target, &opened, &delivery, &sentNano, &e.Opens); err != nil {
		return botaccess.Entry{}, err
	}
	e.Subject, e.Target, e.Delivery = botaccess.Subject(subject), botaccess.Target(target), botaccess.Delivery(delivery)
	e.OpenedAt = time.Unix(0, opened).UTC()
	if sentNano.Valid {
		e.Sent = time.Unix(0, sentNano.Int64).UTC()
	}
	return e, nil
}
