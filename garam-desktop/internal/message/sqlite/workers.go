package sqlite

import (
	"context"
	"database/sql"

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
	if _, err := r.db.ExecContext(ctx,
		"DELETE FROM wake_events WHERE wake = '' AND worker <> '' AND bot = ?1 AND "+
			"ref IN (SELECT value FROM json_each(?2))", bot, list(turns)); err != nil {
		return errorx.Wrap(err, "keep that a worker was read")
	}
	return nil
}

// WorkerWakes implements message.Repository. A press is garam's words
// and not what the owner wrote.
func (r *Repository) WorkerWakes(ctx context.Context, bot, chat string) (int, error) {
	return r.count(ctx,
		"SELECT COUNT(*) FROM worker_wakes WHERE bot = ?1 AND chat = ?2 AND made_at > COALESCE((SELECT MAX(sent_at) FROM messages "+
			"WHERE kind = 'chat' AND sender = 'owner' AND own = 1 AND pressed = 0 AND recipient = ?1), 0)", bot, chat)
}
