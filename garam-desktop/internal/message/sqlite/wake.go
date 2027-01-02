package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// noteLetter keeps that the message id has reached its recipient, where it
// is a letter between bots that has gone: one that may wake it, or a
// quiet one.
func noteLetter(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO wake_events (bot, sender, ref, quiet) "+
			"SELECT m.recipient, m.sender, m.id, m.result = 1 OR m.status_only = 1 FROM messages m "+
			"WHERE m.id = ? AND m.kind = 'mail' AND m.state = 'sent' AND "+betweenBots, id)
	return err
}

// unfinished is a pressed event whose turn failed after it reached its
// bot, or was stopped, which ends a turn as done.
const unfinished = "pressed = 1 AND EXISTS (SELECT 1 FROM tasks t WHERE t.message = wake_events.wake " +
	"AND (t.stop = 1 AND t.state IN ('done', 'failed') OR t.state = 'failed' AND wake_events.given = 1))"

// SettleWakes implements message.Repository. A press is spent on the turn
// that reached its bot: where that one did not end, the request waits for
// another press. A wake whose turn ended has
// done its work, and one that failed or is gone is to be made again. A
// message the bot has read needs no first wake. What the hour's limits
// no longer count is forgotten.
func (r *Repository) SettleWakes(ctx context.Context, now time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"INSERT OR REPLACE INTO held_requests (bot, ref, sender, failed) " +
				"SELECT bot, ref, sender, 1 FROM wake_events WHERE " + unfinished,
			"DELETE FROM wake_events WHERE " + unfinished,
			"DELETE FROM wake_events WHERE wake IN (SELECT message FROM tasks WHERE state = 'done')",
			"UPDATE wake_events SET wake = '' WHERE wake <> '' AND " +
				"wake NOT IN (SELECT message FROM tasks WHERE state IN ('pending', 'given'))",
			"DELETE FROM wake_events WHERE wake = '' AND announced = 0 AND pressed = 0 AND ref IN (SELECT id FROM messages WHERE read = 1)",
		} {
			if _, err := tx.ExecContext(ctx, change); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM wakes_made WHERE made_at <= ?", now.Add(-2*time.Hour).UnixMilli())
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "settle the wakes")
	}
	return nil
}

// WakeEvents implements message.Repository.
func (r *Repository) WakeEvents(ctx context.Context, now time.Time) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		// A further chat's wait is held up by that chat's turns alone, and
		// what is of the first chat by its lane's.
		"SELECT "+eventColumns+" FROM wake_events e WHERE wake = '' AND due <= ? AND NOT EXISTS "+
			"(SELECT 1 FROM tasks t JOIN messages m ON m.id = t.message WHERE t.bot = e.bot "+
			"AND t.state IN ('pending', 'given') AND IIF(e.chat = '', t.lane = t.bot, m.chat = e.chat)) "+
			"ORDER BY id", now.UnixMilli())
	if err != nil {
		return nil, errorx.Wrap(err, "list what may wake")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list what may wake")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// Letters implements message.Repository.
func (r *Repository) Letters(ctx context.Context, bot string) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM wake_events WHERE wake = '' AND bot = ? AND task = 0 AND due = 0 AND worker = '' AND quiet = 0 "+
			"AND ref NOT IN (SELECT id FROM messages WHERE read = 1) ORDER BY id", bot)
	if err != nil {
		return nil, errorx.Wrap(err, "list the waiting letters")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the waiting letters")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

const eventColumns = "id, bot, sender, ref, task, chain, depth, marks, due, watch, about, ended, seen, pressed, quiet, isolation, beginner_kind, beginner, worker, chat"

func scanEvent(rows *sql.Rows) (message.WakeEvent, error) {
	var e message.WakeEvent
	var due, seen int64
	err := rows.Scan(&e.ID, &e.Bot, &e.Sender, &e.Ref, &e.Task,
		&e.Origin.Chain, &e.Origin.Depth, &e.Origin.Marks, &due,
		&e.Watch, &e.About, &e.Ended, &seen, &e.Pressed, &e.Quiet, &e.Isolation,
		&e.Beginner.Kind, &e.Beginner.ID, &e.Worker, &e.Chat)
	if due != 0 {
		e.Due = time.UnixMilli(due).UTC()
	}
	if seen != 0 {
		e.Seen = time.UnixMilli(seen).UTC()
	}
	return e, err
}

// UnannouncedLetters implements message.Repository.
func (r *Repository) UnannouncedLetters(ctx context.Context) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM wake_events WHERE wake = '' AND task = 0 AND due = 0 AND worker = '' AND pressed = 0 ORDER BY id")
	if err != nil {
		return nil, errorx.Wrap(err, "list the letters not yet announced")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the letters not yet announced")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// AddWait implements message.Repository.
func (r *Repository) AddWait(ctx context.Context, e message.WakeEvent) error {
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO wake_events (bot, chat, sender, ref, chain, depth, marks, due, watch, about, note, made, isolation, beginner_kind, beginner) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		e.Bot, e.Chat, e.Sender, e.Ref, e.Origin.Chain, e.Origin.Depth, e.Origin.Marks, e.Due.UnixMilli(),
		e.Watch, e.About, e.Note, e.Made.UnixMilli(), e.Isolation, e.Beginner.Kind, e.Beginner.ID); err != nil {
		return errorx.Wrap(err, "keep the wait")
	}
	return nil
}

// Waits implements message.Repository.
func (r *Repository) Waits(ctx context.Context, bot string) ([]message.Wait, error) {
	return r.waits(ctx, "bot = ? AND ", bot)
}

// KeepWaitUnder implements message.Repository.
func (r *Repository) KeepWaitUnder(ctx context.Context, bot, id, isolation string) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE wake_events SET isolation = ? WHERE bot = ? AND ref = ? AND due > 0", isolation, bot, id); err != nil {
		return errorx.Wrap(err, "keep the wait's isolation")
	}
	return nil
}

// HeldWaits implements message.Repository.
func (r *Repository) HeldWaits(ctx context.Context) ([]message.Wait, error) {
	return r.waits(ctx, "")
}

// waits lists the waits not yet announced that where holds for.
func (r *Repository) waits(ctx context.Context, where string, args ...any) (all []message.Wait, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT ref, bot, due, about, note, made, isolation, chat FROM wake_events WHERE "+where+
			"due > 0 AND wake = '' ORDER BY due, id", args...)
	if err != nil {
		return nil, errorx.Wrap(err, "list the waits")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var w message.Wait
		var due, made int64
		if err := rows.Scan(&w.ID, &w.Bot, &due, &w.For, &w.Note, &made, &w.Isolation, &w.Chat); err != nil {
			return nil, errorx.Wrap(err, "list the waits")
		}
		w.At = time.UnixMilli(due).UTC()
		if made > 0 {
			w.Made = time.UnixMilli(made).UTC()
		}
		all = append(all, w)
	}
	return all, rows.Err()
}

// CancelWait implements message.Repository.
func (r *Repository) CancelWait(ctx context.Context, bot, id string) (bool, error) {
	done, err := r.db.ExecContext(ctx,
		"DELETE FROM wake_events WHERE bot = ? AND ref = ? AND due > 0 AND wake = ''", bot, id)
	if err != nil {
		return false, errorx.Wrap(err, "cancel a wait")
	}
	n, err := done.RowsAffected()
	return n > 0, err
}

// Watches implements message.Repository.
func (r *Repository) Watches(ctx context.Context, now time.Time) (all []message.Watch, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT ref, bot, watch FROM wake_events WHERE watch <> '' AND ended = '' AND wake = '' "+
			"AND due > ? ORDER BY id", now.UnixMilli())
	if err != nil {
		return nil, errorx.Wrap(err, "list what is watched")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var w message.Watch
		if err := rows.Scan(&w.ID, &w.Bot, &w.Data); err != nil {
			return nil, errorx.Wrap(err, "list what is watched")
		}
		all = append(all, w)
	}
	return all, rows.Err()
}

// Watching implements message.Repository.
func (r *Repository) Watching(ctx context.Context, id, data string, seen time.Time) error {
	var read int64
	if !seen.IsZero() {
		read = seen.UnixMilli()
	}
	if _, err := r.db.ExecContext(ctx,
		"UPDATE wake_events SET watch = ?, seen = MAX(seen, ?) WHERE ref = ? AND watch <> '' AND ended = ''",
		data, read, id); err != nil {
		return errorx.Wrap(err, "keep what was read of a wait")
	}
	return nil
}

// EndWatch implements message.Repository.
func (r *Repository) EndWatch(ctx context.Context, id, how string, now time.Time) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE wake_events SET ended = ?, due = ? WHERE ref = ? AND watch <> '' AND ended = ''",
		how, now.UnixMilli(), id); err != nil {
		return errorx.Wrap(err, "end a wait")
	}
	return nil
}

// AddTaskEvent implements message.Repository. A change that waits for
// the same bot, sender and task stands for the one before.
func (r *Repository) AddTaskEvent(ctx context.Context, e message.WakeEvent) error {
	err := r.write(ctx, func(tx *sql.Tx) error { return addTaskEvent(ctx, tx, e) })
	if err != nil {
		return errorx.Wrap(err, "keep what happened in a task")
	}
	return nil
}

// AddOwnerEvent implements message.Repository.
func (r *Repository) AddOwnerEvent(ctx context.Context, e message.WakeEvent, act string, told bool) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO task_told (page, act, bot) VALUES (?, ?, ?)", e.Ref, act, e.Bot)
		if err != nil {
			return err
		}
		if n, err := done.RowsAffected(); err != nil || n == 0 || told {
			return err
		}
		return addTaskEvent(ctx, tx, e)
	})
	if err != nil {
		return errorx.Wrap(err, "keep what the owner did on a task")
	}
	return nil
}

// ActsSince implements message.Repository.
func (r *Repository) ActsSince(ctx context.Context) (time.Time, error) {
	var at int64
	if err := r.db.QueryRowContext(ctx, "SELECT at FROM task_told_since").Scan(&at); err != nil {
		return time.Time{}, errorx.Wrap(err, "read since when the owner's acts wake")
	}
	return time.UnixMilli(at).UTC(), nil
}

func addTaskEvent(ctx context.Context, tx *sql.Tx, e message.WakeEvent) error {
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM wake_events WHERE wake = '' AND task = 1 AND bot = ? AND sender = ? AND ref = ?",
		e.Bot, e.Sender, e.Ref); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		"INSERT INTO wake_events (bot, sender, ref, task, chain, depth, marks) VALUES (?, ?, ?, 1, ?, ?, ?)",
		e.Bot, e.Sender, e.Ref, e.Origin.Chain, e.Origin.Depth, e.Origin.Marks)
	return err
}

// LastWakeEvent implements message.Repository.
func (r *Repository) LastWakeEvent(ctx context.Context) (int64, error) {
	var id int64
	if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM wake_events").Scan(&id); err != nil {
		return 0, errorx.Wrap(err, "read what has happened")
	}
	return id, nil
}

// SeenTask implements message.Repository.
func (r *Repository) SeenTask(ctx context.Context, bot, page string, upTo int64) error {
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM wake_events WHERE wake = '' AND task = 1 AND bot = ? AND ref = ? AND id <= ?",
		bot, page, upTo); err != nil {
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
		if err := insertMessage(ctx, tx, m, ""); err != nil {
			return err
		}
		if err := addTask(ctx, tx, m.ID, m.Recipient); err != nil {
			return err
		}
		for _, id := range events {
			if _, err := tx.ExecContext(ctx, "UPDATE wake_events SET wake = ?, announced = 1 WHERE id = ?", m.ID, id); err != nil {
				return err
			}
		}
		if m.Woke != nil && m.Woke.Workers != nil {
			// The first chat's ID is the bot's, and a wake in no chat counts there.
			if _, err := tx.ExecContext(ctx, "INSERT INTO worker_wakes (wake, bot, chat, made_at) VALUES (?, ?, ?, ?)",
				m.ID, m.Recipient, cmp.Or(m.Chat, m.Recipient), m.SentAt.UnixMilli()); err != nil {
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

// Limit implements message.Repository. The owner is told of a hold once,
// and of one that came back no sooner than an hour after the last time.
func (r *Repository) Limit(
	ctx context.Context, bot string, failing message.LimitKind, held bool, now time.Time,
) error {
	var err error
	if held {
		_, err = r.db.ExecContext(ctx,
			"INSERT INTO wake_limited (bot, failing) VALUES (?, ?) ON CONFLICT (bot, failing) DO UPDATE SET "+
				"held = 1, told = CASE WHEN held = 0 AND told_at <= ? THEN 0 ELSE told END",
			bot, failing, now.Add(-time.Hour).UnixMilli())
	} else {
		_, err = r.db.ExecContext(ctx, "UPDATE wake_limited SET held = 0 WHERE bot = ? AND failing = ?", bot, failing)
	}
	if err != nil {
		return errorx.Wrap(err, "keep the limit of a bot's wakes")
	}
	return nil
}

// ClaimLimited implements message.Repository.
func (r *Repository) ClaimLimited(ctx context.Context, now time.Time) (all []message.Limited, err error) {
	rows, err := r.db.QueryContext(ctx,
		"UPDATE wake_limited SET told = 1, told_at = ? WHERE told = 0 AND held = 1 RETURNING bot, failing",
		now.UnixMilli())
	if err != nil {
		return nil, errorx.Wrap(err, "read whom a limit holds")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var l message.Limited
		if err := rows.Scan(&l.Bot, &l.Kind); err != nil {
			return nil, errorx.Wrap(err, "read whom a limit holds")
		}
		all = append(all, l)
	}
	return all, rows.Err()
}

// ClaimUntold implements message.Repository.
func (r *Repository) ClaimUntold(ctx context.Context) (all []message.Unwoken, err error) {
	rows, err := r.db.QueryContext(ctx, "DELETE FROM untold_mail RETURNING bot, sender")
	if err != nil {
		return nil, errorx.Wrap(err, "read what the owner is to be told of")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var u message.Unwoken
		if err := rows.Scan(&u.Bot, &u.Sender); err != nil {
			return nil, errorx.Wrap(err, "read what the owner is to be told of")
		}
		all = append(all, u)
	}
	return all, rows.Err()
}

// WakeFailures implements message.Repository. The row ends with a wake
// that ran to its end, or with an answer to the owner's own words.
func (r *Repository) WakeFailures(ctx context.Context, bot string) (int, time.Time, error) {
	var n int
	var last int64
	err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(MAX(t.ended_at), 0) FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE t.bot = ?1 AND t.state = 'failed' AND m.wake = 1 AND t.ended_at > ("+
			"SELECT COALESCE(MAX(d.ended_at), 0) FROM tasks d JOIN messages o ON o.id = d.message "+
			"WHERE d.bot = ?1 AND d.state = 'done' AND (o.wake = 1 OR (o.sender = 'owner' AND o.own = 1 "+
			"AND EXISTS (SELECT 1 FROM messages a WHERE a.replied_to = o.id AND a.result = 1))))",
		bot).Scan(&n, &last)
	if err != nil {
		return 0, time.Time{}, errorx.Wrap(err, "count a bot's failed wakes")
	}
	return n, time.UnixMilli(last).UTC(), nil
}

// EventsOf implements message.Repository.
func (r *Repository) EventsOf(ctx context.Context, wake string) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM wake_events WHERE wake = ? ORDER BY id", wake)
	if err != nil {
		return nil, errorx.Wrap(err, "list what a wake announced")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list what a wake announced")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// TakeBackWake implements message.Repository.
func (r *Repository) TakeBackWake(ctx context.Context, wake string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"UPDATE wake_events SET wake = '' WHERE wake = ?",
			"DELETE FROM wakes_made WHERE wake = ?",
			"DELETE FROM worker_wakes WHERE wake = ?",
			"DELETE FROM work_steps WHERE message = ?",
			"DELETE FROM tasks WHERE message = ?",
			"DELETE FROM messages WHERE id = ?",
		} {
			if _, err := tx.ExecContext(ctx, change, wake); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errorx.Wrap(err, "take back a wake")
	}
	return nil
}

// ForgetWakes implements message.Repository.
func (r *Repository) ForgetWakes(ctx context.Context, bot string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		for _, change := range []string{
			"DELETE FROM wake_off WHERE bot = ?",
			"DELETE FROM bot_askers WHERE ?1 IN (bot, asker)",
			"DELETE FROM started_requests WHERE ?1 IN (bot, asker)",
			"DELETE FROM held_requests WHERE ?1 IN (bot, sender)",
			"DELETE FROM wake_events WHERE pressed = 1 AND sender = ?",
			"DELETE FROM untold_mail WHERE bot = ?",
			"DELETE FROM wake_limited WHERE bot = ?",
			"DELETE FROM wake_events WHERE bot = ?",
			"DELETE FROM wakes_made WHERE bot = ?",
			"DELETE FROM worker_told WHERE bot = ?",
			"DELETE FROM worker_wakes WHERE bot = ?",
		} {
			if _, err := tx.ExecContext(ctx, change, bot); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return errorx.Wrap(err, "forget a bot's wakes")
	}
	return nil
}
