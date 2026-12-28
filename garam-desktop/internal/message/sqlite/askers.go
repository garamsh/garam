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
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO bot_askers (bot, asker, by_itself) VALUES (?, ?, ?) "+
				"ON CONFLICT (bot, asker) DO UPDATE SET by_itself = excluded.by_itself",
			bot, asker.Bot, asker.ByItself); err != nil || asker.ByItself {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM started_requests WHERE bot = ? AND asker = ?", bot, asker.Bot)
		return err
	})
	return errorx.Wrap(err, "keep a bot's asker")
}

// RemoveAsker implements message.Repository.
func (r *Repository) RemoveAsker(ctx context.Context, bot, asker string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"DELETE FROM bot_askers WHERE bot = ? AND asker = ?",
			"DELETE FROM started_requests WHERE bot = ? AND asker = ?",
		} {
			if _, err := tx.ExecContext(ctx, change, bot, asker); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "take off a bot's asker")
}

// StartRequests implements message.Repository.
func (r *Repository) StartRequests(ctx context.Context, bot string, starts []message.Started) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, one := range starts {
			// Read and written in one statement, so that one taken off
			// meanwhile leaves nothing.
			if _, err := tx.ExecContext(ctx,
				"INSERT OR IGNORE INTO started_requests (bot, ref, asker) SELECT bot, ?, asker FROM bot_askers "+
					"WHERE bot = ? AND asker = ? AND by_itself = 1", one.Ref, bot, one.Asker); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "keep the started requests")
}

// StartedBy implements message.Repository.
func (r *Repository) StartedBy(ctx context.Context, bot, ref string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT s.asker FROM started_requests s JOIN bot_askers a ON a.bot = s.bot AND a.asker = s.asker "+
			"WHERE s.bot = ? AND s.ref = ? ORDER BY s.asker", bot, ref)
	if err != nil {
		return nil, errorx.Wrap(err, "read who started a request")
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errorx.Wrap(err, "read who started a request")
		}
		out = append(out, id)
	}
	return out, errorx.Wrap(rows.Err(), "read who started a request")
}
