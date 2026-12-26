package sqlite

import (
	"context"
	"database/sql"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// AddIn keeps m in tx, with a task for bot where bot is not empty: what
// an answer to a card sends goes in one transaction with the answer.
func AddIn(ctx context.Context, tx *sql.Tx, m message.Message, bot string) error {
	if _, err := tx.ExecContext(ctx, insert, values(m)...); err != nil {
		return err
	}
	return addTask(ctx, tx, m.ID, bot)
}
