package sqlite

import (
	"context"
	"database/sql"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// Askers implements message.Repository.
func (r *Repository) Askers(ctx context.Context, bot string) ([]message.Asker, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT asker, by_itself FROM bot_askers WHERE bot = ? ORDER BY asker", bot)
	if err != nil {
		return nil, errorx.Wrap(err, "read a bot's askers")
	}
	defer rows.Close()
	var out []message.Asker
	for rows.Next() {
		var a message.Asker
		if err := rows.Scan(&a.Bot, &a.ByItself); err != nil {
			return nil, errorx.Wrap(err, "read a bot's askers")
		}
		out = append(out, a)
	}
	return out, errorx.Wrap(rows.Err(), "read a bot's askers")
}

// SetAsker implements message.Repository.
func (r *Repository) SetAsker(ctx context.Context, bot string, asker message.Asker) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO bot_askers (bot, asker, by_itself) VALUES (?, ?, ?) "+
			"ON CONFLICT (bot, asker) DO UPDATE SET by_itself = excluded.by_itself", bot, asker.Bot, asker.ByItself)
	return errorx.Wrap(err, "keep a bot's asker")
}

// RemoveAsker implements message.Repository.
func (r *Repository) RemoveAsker(ctx context.Context, bot, asker string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM bot_askers WHERE bot = ? AND asker = ?", bot, asker)
	return errorx.Wrap(err, "take off a bot's asker")
}

// StartRequests implements message.Repository.
func (r *Repository) StartRequests(ctx context.Context, bot string, refs []string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, ref := range refs {
			if _, err := tx.ExecContext(ctx,
				"INSERT OR IGNORE INTO started_requests (bot, ref) VALUES (?, ?)", bot, ref); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "keep the started requests")
}

// RequestStarted implements message.Repository.
func (r *Repository) RequestStarted(ctx context.Context, bot, ref string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM started_requests WHERE bot = ? AND ref = ?", bot, ref)
	return n > 0, err
}
