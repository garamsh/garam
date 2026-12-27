package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// noteLetter keeps that the message id may wake its recipient, where it
// is a letter between bots that has gone.
func noteLetter(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO wake_events (bot, sender, ref) SELECT m.recipient, m.sender, m.id FROM messages m "+
			"WHERE m.id = ? AND m.kind = 'mail' AND m.state = 'sent' AND m.result = 0 AND m.status_only = 0 AND "+betweenBots, id)
	return err
}

// SettleWakes implements message.Repository. A wake whose turn ended has
// done its work, and one that failed or is gone is to be made again. A
// message the bot has read needs no wake.
func (r *Repository) SettleWakes(ctx context.Context) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"DELETE FROM wake_events WHERE wake IN (SELECT message FROM tasks WHERE state = 'done')",
			"UPDATE wake_events SET wake = '' WHERE wake <> '' AND " +
				"wake NOT IN (SELECT message FROM tasks WHERE state IN ('pending', 'given'))",
			"DELETE FROM wake_events WHERE wake = '' AND ref IN (SELECT id FROM messages WHERE read = 1)",
		} {
			if _, err := tx.ExecContext(ctx, change); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errorx.Wrap(err, "settle the wakes")
	}
	return nil
}

// WakeEvents implements message.Repository.
func (r *Repository) WakeEvents(ctx context.Context) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, bot, sender, ref, task, chain, depth, marks FROM wake_events WHERE wake = '' AND bot NOT IN "+
			"(SELECT bot FROM tasks WHERE state IN ('pending', 'given')) ORDER BY id")
	if err != nil {
		return nil, errorx.Wrap(err, "list what may wake")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var e message.WakeEvent
		if err := rows.Scan(&e.ID, &e.Bot, &e.Sender, &e.Ref, &e.Task,
			&e.Origin.Chain, &e.Origin.Depth, &e.Origin.Marks); err != nil {
			return nil, errorx.Wrap(err, "list what may wake")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// AddTaskEvent implements message.Repository. A change that waits for
// the same bot, sender and task stands for the one before.
func (r *Repository) AddTaskEvent(ctx context.Context, e message.WakeEvent) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM wake_events WHERE wake = '' AND task = 1 AND bot = ? AND sender = ? AND ref = ?",
			e.Bot, e.Sender, e.Ref); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO wake_events (bot, sender, ref, task, chain, depth, marks) VALUES (?, ?, ?, 1, ?, ?, ?)",
			e.Bot, e.Sender, e.Ref, e.Origin.Chain, e.Origin.Depth, e.Origin.Marks)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "keep what happened in a task")
	}
	return nil
}

// SeenTask implements message.Repository.
func (r *Repository) SeenTask(ctx context.Context, bot, page string) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM wake_events WHERE wake = '' AND task = 1 AND bot = ? AND ref = ?", bot, page); err != nil {
		return errorx.Wrap(err, "keep that a task was read")
	}
	return nil
}

// WakeOff implements message.Repository.
func (r *Repository) WakeOff(ctx context.Context, bot string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM wake_off WHERE bot = ?", bot)
	return n > 0, err
}

// SetWakeOff implements message.Repository.
func (r *Repository) SetWakeOff(ctx context.Context, bot string, off bool) error {
	change := "DELETE FROM wake_off WHERE bot = ?"
	if off {
		change = "INSERT OR IGNORE INTO wake_off (bot) VALUES (?)"
	}
	if _, err := r.db.ExecContext(ctx, change, bot); err != nil {
		return errorx.Wrap(err, "keep who wakes a bot")
	}
	return nil
}

// DropWakeEvents implements message.Repository.
func (r *Repository) DropWakeEvents(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		if _, err := r.db.ExecContext(ctx, "DELETE FROM wake_events WHERE id = ?", id); err != nil {
			return errorx.Wrap(err, "drop what wakes nobody")
		}
	}
	return nil
}

// AddWake implements message.Repository.
func (r *Repository) AddWake(ctx context.Context, m message.Message, events []int64, senders []string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, insert, values(m)...); err != nil {
			return err
		}
		if err := addTask(ctx, tx, m.ID, m.Recipient); err != nil {
			return err
		}
		for _, id := range events {
			if _, err := tx.ExecContext(ctx, "UPDATE wake_events SET wake = ? WHERE id = ?", m.ID, id); err != nil {
				return err
			}
		}
		for _, sender := range senders {
			if _, err := tx.ExecContext(ctx, "INSERT INTO wakes_made (wake, bot, sender, made_at) VALUES (?, ?, ?, ?)",
				m.ID, m.Recipient, sender, m.SentAt.UnixMilli()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errorx.Wrap(err, "keep the wake")
	}
	return nil
}

// WakesSince implements message.Repository.
func (r *Repository) WakesSince(ctx context.Context, bot string, since time.Time) (int, error) {
	return r.count(ctx, "SELECT COUNT(DISTINCT wake) FROM wakes_made WHERE bot = ? AND made_at > ?",
		bot, since.UnixMilli())
}

// WakesNaming implements message.Repository.
func (r *Repository) WakesNaming(ctx context.Context, bot, sender string, since time.Time) (int, error) {
	return r.count(ctx, "SELECT COUNT(*) FROM wakes_made WHERE bot = ? AND sender = ? AND made_at > ?",
		bot, sender, since.UnixMilli())
}

// OwnersWord implements message.Repository.
func (r *Repository) OwnersWord(ctx context.Context, bot string) (time.Time, error) {
	var at sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		"SELECT MAX(sent_at) FROM messages WHERE sender = 'owner' AND own = 1 AND recipient = ?", bot).Scan(&at)
	if err != nil {
		return time.Time{}, errorx.Wrap(err, "read the owner's last word")
	}
	if !at.Valid {
		return time.Time{}, nil
	}
	return time.UnixMilli(at.Int64).UTC(), nil
}

// Announced implements message.Repository.
func (r *Repository) Announced(ctx context.Context, wake, ref string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM wake_events WHERE wake = ? AND ref = ?", wake, ref)
	return n > 0, err
}

// Limit implements message.Repository.
func (r *Repository) Limit(ctx context.Context, bot string, held bool) error {
	change := "DELETE FROM wake_limited WHERE bot = ?"
	if held {
		change = "INSERT OR IGNORE INTO wake_limited (bot) VALUES (?)"
	}
	if _, err := r.db.ExecContext(ctx, change, bot); err != nil {
		return errorx.Wrap(err, "keep the limit of a bot's wakes")
	}
	return nil
}

// ClaimLimited implements message.Repository.
func (r *Repository) ClaimLimited(ctx context.Context) (bots []string, err error) {
	rows, err := r.db.QueryContext(ctx, "UPDATE wake_limited SET told = 1 WHERE told = 0 RETURNING bot")
	if err != nil {
		return nil, errorx.Wrap(err, "read whom a limit holds")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var bot string
		if err := rows.Scan(&bot); err != nil {
			return nil, errorx.Wrap(err, "read whom a limit holds")
		}
		bots = append(bots, bot)
	}
	return bots, rows.Err()
}
