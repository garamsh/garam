package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// turnOf is the task of the bot ?1 that is the message ?2, or, where ?2
// is empty, the one it has in hand.
const turnOf = "bot = ?1 AND (message = ?2 OR ?2 = '' AND state = 'given')"

// MarkTurn implements message.Repository.
func (r *Repository) MarkTurn(ctx context.Context, bot, task string, marks message.Marks) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE tasks SET marks = marks | ?3 WHERE "+turnOf, bot, task, marks); err != nil {
		return errorx.Wrap(err, "mark the turn")
	}
	return nil
}

// TurnMarks implements message.Repository.
func (r *Repository) TurnMarks(ctx context.Context, bot, task string) (message.Marks, error) {
	var marks message.Marks
	err := r.db.QueryRowContext(ctx,
		"SELECT t.marks | m.marks FROM tasks t JOIN messages m ON m.id = t.message WHERE t.bot = ?1 AND "+
			"(t.message = ?2 OR ?2 = '' AND t.state = 'given')", bot, task).Scan(&marks)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, errorx.Wrap(err, "read the turn's marks")
	}
	return marks, nil
}

// MarkItems implements message.Repository.
func (r *Repository) MarkItems(ctx context.Context, items []string, marks message.Marks) error {
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO marked_items (item, marks) SELECT value, ?2 FROM json_each(?1) WHERE value <> '' "+
			"ON CONFLICT (item) DO UPDATE SET marks = marks | excluded.marks", list(items), marks); err != nil {
		return errorx.Wrap(err, "mark what the turn wrote")
	}
	return nil
}

// ItemsMarked implements message.Repository.
func (r *Repository) ItemsMarked(ctx context.Context, items []string) (bool, error) {
	n, err := r.count(ctx, "SELECT COUNT(*) FROM marked_items WHERE item IN (SELECT value FROM json_each(?))", list(items))
	if err != nil {
		return false, errorx.Wrap(err, "read the marks")
	}
	return n > 0, nil
}
