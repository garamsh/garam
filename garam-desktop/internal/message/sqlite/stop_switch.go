package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// StopSwitch implements message.Repository.
func (r *Repository) StopSwitch(ctx context.Context) (message.StopSwitch, error) {
	var held message.StopSwitch
	var released int64
	if err := r.db.QueryRowContext(ctx, "SELECT is_on, released_at FROM stop_switch WHERE id = 1").
		Scan(&held.On, &released); err != nil {
		return message.StopSwitch{}, fmt.Errorf("read the stop switch: %w", err)
	}
	if released != 0 {
		held.ReleasedAt = time.UnixMilli(released).UTC()
	}
	return held, nil
}

// SetStopSwitch implements message.Repository.
func (r *Repository) SetStopSwitch(ctx context.Context, on bool, at time.Time) error {
	err := r.write(ctx, func(tx *sql.Tx) error {
		if !on {
			_, err := tx.ExecContext(ctx,
				"UPDATE stop_switch SET is_on = 0, released_at = ? WHERE id = 1 AND is_on = 1", at.UnixMilli())
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE stop_switch SET is_on = 1 WHERE id = 1"); err != nil {
			return err
		}
		// A wake the switch cuts off is announced again once it is off.
		if _, err := tx.ExecContext(ctx,
			"UPDATE wake_events SET wake = '' WHERE pressed = 0 AND wake IN (SELECT message FROM tasks "+
				"WHERE state IN ('pending', 'given'))"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"UPDATE tasks SET stop = 1, stop_owed = 1 WHERE state IN ('pending', 'given') AND stop = 0 "+
				"AND message IN (SELECT id FROM messages WHERE by_itself = 1)")
		return err
	})
	if err != nil {
		return fmt.Errorf("keep the stop switch: %w", err)
	}
	return nil
}
