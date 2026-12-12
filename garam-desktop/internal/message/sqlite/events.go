package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// AddToolUse implements message.Repository.
func (r *Repository) AddToolUse(ctx context.Context, u message.ToolUse) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO tool_uses (id, bot, task, tool, used_at) VALUES (?, ?, ?, ?, ?)",
		u.ID, u.Bot, u.Task, u.Tool, u.At.UnixMilli())
	if err != nil {
		return errorx.Wrap(err, "keep the tool use")
	}
	return nil
}

// eventsQuery is the tool uses of the tasks of one conversation, and
// the answers other bots sent into the wake chains those tasks
// started, in the order they happened.
const eventsQuery = "SELECT kind, id, sender, task, tool, body, at FROM (" +
	"SELECT 'toolUse' AS kind, u.id AS id, u.bot AS sender, u.task AS task, u.tool AS tool, '' AS body, " +
	"u.used_at AS at, u.seq AS seq FROM tool_uses u JOIN messages m ON m.id = u.task " +
	"WHERE ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 " +
	"UNION ALL " +
	"SELECT 'answer', x.id, x.sender, m.id, '', x.body, x.sent_at, x.seq FROM messages x " +
	"JOIN messages m ON m.id = x.chain " +
	"WHERE ((m.sender = ?1 AND m.recipient = ?2) OR (m.sender = ?2 AND m.recipient = ?1)) AND m.thread = ?3 " +
	"AND x.kind = 'chat' AND x.state = 'sent' AND x.sender NOT IN (?1, ?2) AND x.recipient IN (?1, ?2)" +
	") ORDER BY at, kind DESC, seq"

// Events implements message.Repository.
func (r *Repository) Events(ctx context.Context, a, b, thread string) (all []message.Event, err error) {
	rows, err := r.db.QueryContext(ctx, eventsQuery, a, b, thread)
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
	return all, rows.Err()
}
