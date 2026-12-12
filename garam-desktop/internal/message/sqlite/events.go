package sqlite

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// AddToolUse implements message.Repository. It keeps the newest
// message.MaxToolUses of the conversation the task is in, and drops the
// older ones in the same transaction.
func (r *Repository) AddToolUse(ctx context.Context, u message.ToolUse) (err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "keep the tool use")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	// The scope is the bot the task was sent to and its thread; a task
	// that is not a message here is in the bot's default thread.
	scope := `COALESCE((SELECT m.recipient || char(0) || m.thread FROM messages m WHERE m.id = ?3), ?2 || char(0))`
	if _, err = tx.ExecContext(ctx,
		"INSERT INTO tool_uses (id, bot, task, tool, scope, used_at) VALUES (?1, ?2, ?3, ?4, "+scope+", ?5)",
		u.ID, u.Bot, u.Task, u.Tool, u.At.UnixMilli()); err != nil {
		return errorx.Wrap(err, "keep the tool use")
	}
	if _, err = tx.ExecContext(ctx,
		"DELETE FROM tool_uses WHERE scope = (SELECT scope FROM tool_uses WHERE id = ?1) AND seq <= "+
			"COALESCE((SELECT seq FROM tool_uses WHERE scope = (SELECT scope FROM tool_uses WHERE id = ?1) "+
			"ORDER BY seq DESC LIMIT 1 OFFSET ?2), 0)",
		u.ID, message.MaxToolUses); err != nil {
		return errorx.Wrap(err, "drop the old tool uses")
	}
	return errorx.Wrap(tx.Commit(), "keep the tool use")
}

// eventsQuery is the tool uses of the tasks of one conversation, and
// the answers other bots sent into the wake chains those tasks
// started, in the order they happened.
const eventsQuery = "SELECT kind, id, sender, task, tool, body, at FROM (" +
	"SELECT 'toolUse' AS kind, u.id AS id, u.bot AS sender, u.task AS task, u.tool AS tool, '' AS body, " +
	"u.used_at AS at, u.seq AS seq FROM tool_uses u JOIN messages m ON m.id = u.task " +
	"WHERE ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 " +
	"UNION ALL " +
	"SELECT 'workerStart', t.message, t.bot, t.message, '', '', t.started_at, 0 FROM tasks t JOIN messages m ON m.id = t.message " +
	"WHERE t.started_at IS NOT NULL AND ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 " +
	"UNION ALL " +
	"SELECT 'answer', x.id, x.sender, m.id, '', x.body, x.sent_at, x.seq FROM messages x " +
	"JOIN messages m ON m.id = x.chain " +
	"WHERE ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 " +
	"AND x.kind = 'chat' AND x.state = 'sent' AND x.sender NOT IN (?1, ?2) AND x.recipient IN (?1, ?2)" +
	") ORDER BY at DESC, kind, seq DESC LIMIT ?4"

// Events implements message.Repository.
func (r *Repository) Events(ctx context.Context, a, b, thread string) (all []message.Event, err error) {
	rows, err := r.db.QueryContext(ctx, eventsQuery, a, b, thread, message.MaxEvents)
	if err != nil {
		return nil, errorx.Wrap(err, "read the events")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var e message.Event
		var at int64
		if err := rows.Scan(&e.Kind, &e.ID, &e.Sender, &e.Task, &e.Tool, &e.Body, &at); err != nil {
			return nil, errorx.Wrap(err, "read the events")
		}
		e.At = time.UnixMilli(at).UTC()
		all = append(all, e)
	}
	// The newest were read; the conversation shows them oldest first.
	slices.Reverse(all)
	return all, rows.Err()
}
