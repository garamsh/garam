package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// AddWorkerEvent implements message.Repository.
func (r *Repository) AddWorkerEvent(ctx context.Context, e message.WorkerEvent) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO worker_told (turn, bot) VALUES (?, ?)", e.Turn, e.Bot)
		if err != nil {
			return err
		}
		if n, err := done.RowsAffected(); err != nil || n == 0 {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO wake_events (bot, sender, ref, worker) VALUES (?1, ?1, ?2, ?3)", e.Bot, e.Turn, e.Worker)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "keep how a worker's turn ended")
	}
	return nil
}

// SeenWorker implements message.Repository.
func (r *Repository) SeenWorker(ctx context.Context, bot string, turns []string) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		// Kept as told, as one may be read before its end is told of.
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO worker_told (bot, turn) SELECT ?1, value FROM json_each(?2)", bot, list(turns)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"DELETE FROM wake_events WHERE worker <> '' AND bot = ?1 AND ref IN (SELECT value FROM json_each(?2)) AND "+
				"(wake = '' OR wake IN (SELECT message FROM tasks WHERE state = ?3))", bot, list(turns), message.TaskPending)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "keep that a worker was read")
	}
	return nil
}

// WorkerWakes implements message.Repository. A press is garam's words
// and not what the owner wrote.
func (r *Repository) WorkerWakes(ctx context.Context, bot, chat string) (int, error) {
	return r.count(ctx,
		"SELECT COUNT(*) FROM worker_wakes WHERE bot = ?1 AND chat = ?2 AND made_at > COALESCE((SELECT MAX(sent_at) FROM messages "+
			"WHERE kind = 'chat' AND sender = 'owner' AND own = 1 AND pressed = 0 AND recipient = ?1 AND chat = ?2), 0)", bot, chat)
}

// WorkerLeads implements message.Repository.
func (r *Repository) WorkerLeads(ctx context.Context) (bots []string, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT bot FROM wake_events WHERE worker <> '' AND wake = '' AND quiet = 0")
	if err != nil {
		return nil, errorx.Wrap(err, "list the leads of workers")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var bot string
		if err := rows.Scan(&bot); err != nil {
			return nil, errorx.Wrap(err, "list the leads of workers")
		}
		bots = append(bots, bot)
	}
	return bots, rows.Err()
}

// QuietWorker implements message.Repository.
func (r *Repository) QuietWorker(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE wake_events SET quiet = 1, wake = '' WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "keep a worker for the next turn")
	}
	return nil
}

// QuietWorkers implements message.Repository.
func (r *Repository) QuietWorkers(ctx context.Context, bot string) (all []message.WakeEvent, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM wake_events WHERE worker <> '' AND quiet = 1 AND bot = ? ORDER BY id", bot)
	if err != nil {
		return nil, errorx.Wrap(err, "list the workers to tell of")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the workers to tell of")
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// ConversationOf implements message.Repository.
func (r *Repository) ConversationOf(ctx context.Context, turn string) (string, error) {
	var name string
	err := r.db.QueryRowContext(ctx, "SELECT conversation FROM tasks WHERE message = ?", turn).Scan(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", errorx.Wrap(err, "read the conversation of a turn")
	}
	return name, nil
}
