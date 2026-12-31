package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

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
			"DELETE FROM held_requests WHERE bot = ? AND sender = ?",
			"DELETE FROM wake_events WHERE bot = ? AND sender = ? AND pressed = 1",
		} {
			if _, err := tx.ExecContext(ctx, change, bot, asker); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "take off a bot's asker")
}

// HoldRequest implements message.Repository.
func (r *Repository) HoldRequest(ctx context.Context, bot, ref, sender string) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO held_requests (bot, ref, sender) VALUES (?, ?, ?)", bot, ref, sender)
	return errorx.Wrap(err, "keep a request for the owner")
}

// HeldRequests implements message.Repository.
func (r *Repository) HeldRequests(ctx context.Context, bot string) ([]message.WakeEvent, error) {
	return r.held(ctx, bot, "")
}

// HeldRequest implements message.Repository.
func (r *Repository) HeldRequest(ctx context.Context, bot, ref string) (message.WakeEvent, bool, error) {
	held, err := r.held(ctx, bot, ref)
	if err != nil || len(held) == 0 {
		return message.WakeEvent{}, false, err
	}
	return held[0], true, nil
}

// held lists what is held of bot's, the request ref alone where one is named.
func (r *Repository) held(ctx context.Context, bot, ref string) (held []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT ref, sender, failed FROM held_requests WHERE bot = ?1 AND ?2 IN ('', ref) ORDER BY rowid", bot, ref)
	if err != nil {
		return nil, errorx.Wrap(err, "read the held requests")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e := message.WakeEvent{Bot: bot, Pressed: true}
		if err := rows.Scan(&e.Ref, &e.Sender, &e.Unfinished); err != nil {
			return nil, errorx.Wrap(err, "read the held requests")
		}
		held = append(held, e)
	}
	return held, errorx.Wrap(rows.Err(), "read the held requests")
}

// PressRequest implements message.Repository.
func (r *Repository) PressRequest(ctx context.Context, bot, ref, digest string, at time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		kept, err := tx.ExecContext(ctx, "INSERT INTO pressed_requests (bot, sender, ref, digest, pressed_at) "+
			"SELECT bot, sender, ref, ?, ? FROM held_requests WHERE bot = ? AND ref = ?", digest, at.UnixMilli(), bot, ref)
		if err != nil {
			return err
		}
		if n, err := kept.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, message.ErrUnknown)
		}
		for _, change := range []struct {
			query string
			args  []any
		}{
			{"INSERT INTO wake_events (bot, sender, ref, pressed) " +
				"SELECT bot, sender, ref, 1 FROM held_requests WHERE bot = ? AND ref = ?", []any{bot, ref}},
			{"DELETE FROM held_requests WHERE bot = ? AND ref = ?", []any{bot, ref}},
		} {
			if _, err := tx.ExecContext(ctx, change.query, change.args...); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "keep the owner's press")
}

// PressedDigest implements message.Repository.
func (r *Repository) PressedDigest(ctx context.Context, bot, ref string) (string, error) {
	var digest string
	err := r.db.QueryRowContext(ctx,
		"SELECT digest FROM pressed_requests WHERE bot = ? AND ref = ? ORDER BY id DESC LIMIT 1", bot, ref).Scan(&digest)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return digest, errorx.Wrap(err, "read the owner's press")
}

// Pressable implements message.Repository.
func (r *Repository) Pressable(ctx context.Context) (bots []string, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT bot FROM held_requests UNION SELECT bot FROM wake_events WHERE pressed = 1")
	if err != nil {
		return nil, errorx.Wrap(err, "read for whom a press waits")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var bot string
		if err := rows.Scan(&bot); err != nil {
			return nil, errorx.Wrap(err, "read for whom a press waits")
		}
		bots = append(bots, bot)
	}
	return bots, errorx.Wrap(rows.Err(), "read for whom a press waits")
}

// ForgetPresses implements message.Repository.
func (r *Repository) ForgetPresses(ctx context.Context, bot string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"DELETE FROM held_requests WHERE bot = ?",
			"DELETE FROM wake_events WHERE bot = ? AND pressed = 1",
		} {
			if _, err := tx.ExecContext(ctx, change, bot); err != nil {
				return err
			}
		}
		return nil
	})
	return errorx.Wrap(err, "forget what waited for a press")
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
