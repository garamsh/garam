package sqlite

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Unnotified implements message.Repository. A result of kind chat is a
// reply to a person; a hand-off is told of once it is sent, to a person
// only, since a bot's is its task.
func (r *Repository) Unnotified(ctx context.Context) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m WHERE m.notified = 0 AND ("+
			"(m.result = 1 AND m.kind = 'chat') OR (m.item != '' AND m.state = 'sent' AND "+
			"m.recipient IN (SELECT id FROM participants WHERE kind = 'person'))) ORDER BY m.seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the replies and hand-offs to tell of")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, errorx.Wrap(err, "list the replies and hand-offs to tell of")
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// Notified implements message.Repository.
func (r *Repository) Notified(ctx context.Context, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx, "UPDATE messages SET notified = 1 WHERE id = ? AND notified = 0", id)
	if err != nil {
		return false, errorx.Wrap(err, "record the told message")
	}
	recorded, err := result.RowsAffected()
	if err != nil {
		return false, errorx.Wrap(err, "record the told message")
	}
	return recorded > 0, nil
}
