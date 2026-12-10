package sqlite

import (
	"context"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Unnotified implements message.Repository. A result of kind chat is a
// reply to a person.
func (r *Repository) Unnotified(ctx context.Context) (all []message.Message, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+" FROM messages m "+
			"WHERE m.result = 1 AND m.kind = 'chat' AND m.notified = 0 ORDER BY m.seq")
	if err != nil {
		return nil, fmt.Errorf("list the replies to tell of: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var m message.Message
		if err := scan(rows, &m); err != nil {
			return nil, fmt.Errorf("list the replies to tell of: %w", err)
		}
		all = append(all, m)
	}
	return all, rows.Err()
}

// Notified implements message.Repository.
func (r *Repository) Notified(ctx context.Context, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx, "UPDATE messages SET notified = 1 WHERE id = ? AND notified = 0", id)
	if err != nil {
		return false, fmt.Errorf("record the told reply: %w", err)
	}
	recorded, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record the told reply: %w", err)
	}
	return recorded > 0, nil
}
