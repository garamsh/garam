// Package sqlite keeps messages and tasks in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the message.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ message.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const insert = "INSERT INTO messages " +
	"(id, kind, sender, recipient, group_id, body, replied_to, sent_at, state, chain, depth, result, item, thread) " +
	"VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)"

const columns = "m.id, m.kind, m.sender, m.recipient, m.group_id, m.body, COALESCE(m.replied_to, ''), " +
	"m.sent_at, m.state, m.chain, m.depth, m.result, m.item, m.thread"

// Add implements message.Repository.
func (r *Repository) Add(ctx context.Context, m message.Message, bot string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, insert, values(m)...); err != nil {
			return err
		}
		if err := addFiles(ctx, tx, m); err != nil {
			return err
		}
		return addTask(ctx, tx, m.ID, bot)
	})
	if err != nil {
		return fmt.Errorf("keep the message: %w", err)
	}
	return nil
}

// addTask gives bot a pending task for the message id, unless bot is
// empty.
func addTask(ctx context.Context, tx *sql.Tx, id, bot string) error {
	if bot == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO tasks (message, bot, state) VALUES (?, ?, ?)",
		id, bot, message.TaskPending)
	return err
}

// Conversation implements message.Repository. It shows chat, and a
// task's result, which to a bot is mail (ADR-0219 decision 11).
func (r *Repository) Conversation(ctx context.Context, a, b, thread string) (all []message.Entry, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", COALESCE(t.state, '') FROM messages m LEFT JOIN tasks t ON t.message = m.id "+
			"WHERE (m.kind = 'chat' OR m.result = 1) AND m.state = 'sent' AND "+
			"((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 "+
			"ORDER BY m.seq", a, b, thread)
	if err != nil {
		return nil, fmt.Errorf("read the conversation: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var e message.Entry
		if err := scan(rows, &e.Message, &e.Task); err != nil {
			return nil, fmt.Errorf("read the conversation: %w", err)
		}
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.attach(ctx, a, b, thread, all); err != nil {
		return nil, fmt.Errorf("read the conversation: %w", err)
	}
	return all, nil
}

// Conversations implements message.Repository. A conversation's last
// message may be a task's result to a bot, as Conversation shows it.
func (r *Repository) Conversations(
	ctx context.Context, participant string,
) (all []message.Conversation, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m WHERE m.seq IN (SELECT MAX(seq) FROM messages "+
			"WHERE (kind = 'chat' OR result = 1) AND state = 'sent' AND (sender = ?1 OR recipient = ?1) "+
			"GROUP BY CASE WHEN sender = ?1 THEN recipient ELSE sender END, thread) ORDER BY m.seq DESC",
		participant)
	if err != nil {
		return nil, errorx.Wrap(err, "list the conversations")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var c message.Conversation
		if err := scan(rows, &c.Last); err != nil {
			return nil, errorx.Wrap(err, "list the conversations")
		}
		c.With, c.Thread = c.Last.Sender, c.Last.Thread
		if c.With == participant {
			c.With = c.Last.Recipient
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// Heads implements message.Repository.
func (r *Repository) Heads(ctx context.Context) ([]message.Task, error) {
	return r.tasks(ctx, head)
}

// head holds for each bot's one task that has not ended: the given one,
// or else the oldest pending one.
const head = "t.message = (SELECT n.message FROM tasks n JOIN messages o ON o.id = n.message " +
	"WHERE n.bot = t.bot AND n.state IN ('pending', 'given') ORDER BY n.state = 'pending', o.seq LIMIT 1)"

// Untaken implements message.Repository.
func (r *Repository) Untaken(ctx context.Context) ([]message.Task, error) {
	return r.tasks(ctx, "t.state IN ('done', 'failed') AND t.taken = 0")
}

// tasks answers the tasks where holds, oldest first.
func (r *Repository) tasks(ctx context.Context, where string, args ...any) (all []message.Task, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", t.bot, t.state, t.started_at IS NOT NULL FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE "+where+" ORDER BY m.seq", args...)
	if err != nil {
		return nil, fmt.Errorf("list the tasks: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var t message.Task
		if err := scan(rows, &t.Message, &t.Bot, &t.State, &t.Started); err != nil {
			return nil, fmt.Errorf("list the tasks: %w", err)
		}
		all = append(all, t)
	}
	return all, rows.Err()
}

// Given implements message.Repository.
func (r *Repository) Given(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET state = 'given' WHERE message = ? AND state = 'pending'", id); err != nil {
		return fmt.Errorf("record the given task: %w", err)
	}
	return nil
}

// Started implements message.Repository.
func (r *Repository) Started(ctx context.Context, id string, at time.Time) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET started_at = ? WHERE message = ? AND started_at IS NULL", at.UnixMilli(), id); err != nil {
		return fmt.Errorf("record the task's start: %w", err)
	}
	return nil
}

// Finish implements message.Repository.
func (r *Repository) Finish(ctx context.Context, id string, state message.TaskState, reply *message.Message) (bool, error) {
	var ended int64
	err := r.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			"UPDATE tasks SET state = ? WHERE message = ? AND state IN ('pending', 'given')", state, id)
		if err != nil {
			return err
		}
		if ended, err = result.RowsAffected(); err != nil || ended == 0 || reply == nil {
			return err
		}
		_, err = tx.ExecContext(ctx, insert, values(*reply)...)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("end the task: %w", err)
	}
	return ended > 0, nil
}

// Taken implements message.Repository.
func (r *Repository) Taken(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE tasks SET taken = 1 WHERE message = ?", id); err != nil {
		return fmt.Errorf("record the taken task: %w", err)
	}
	return nil
}

// write runs change in one transaction.
func (r *Repository) write(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func values(m message.Message) []any {
	return []any{
		m.ID, m.Kind, m.Sender, m.Recipient, m.Group, m.Body, m.RepliedTo, m.SentAt.UnixMilli(),
		m.State, m.Chain, m.Depth, m.Result, m.Item, thread(m),
	}
}

// thread is the thread m is in, the default one unless it names one.
func thread(m message.Message) string {
	if m.Thread == "" {
		return message.DefaultThread
	}
	return m.Thread
}

// scan reads the columns of one message, and then more.
func scan(row interface{ Scan(...any) error }, m *message.Message, more ...any) error {
	var sentAt int64
	into := append([]any{
		&m.ID, &m.Kind, &m.Sender, &m.Recipient, &m.Group, &m.Body, &m.RepliedTo, &sentAt,
		&m.State, &m.Chain, &m.Depth, &m.Result, &m.Item, &m.Thread,
	}, more...)
	if err := row.Scan(into...); err != nil {
		return err
	}
	m.SentAt = time.UnixMilli(sentAt).UTC()
	return nil
}
