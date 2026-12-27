package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// MarkTurn implements message.Repository.
func (r *Repository) MarkTurn(ctx context.Context, bot, task string, marks message.Marks) error {
	marked, err := r.changed(ctx, "UPDATE tasks SET marks = marks | ?3 WHERE bot = ?1 AND message = ?2", bot, task, marks)
	if err != nil {
		return errorx.Wrap(err, "mark the turn")
	}
	if !marked {
		return message.ErrNoTask
	}
	return nil
}

// TurnMarks implements message.Repository.
func (r *Repository) TurnMarks(ctx context.Context, bot, task string) (message.Marks, error) {
	var marks message.Marks
	err := r.db.QueryRowContext(ctx,
		"SELECT t.marks | "+messageMarks+" FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE t.bot = ?1 AND t.message = ?2", bot, task).Scan(&marks)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, message.ErrNoTask
	}
	if err != nil {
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
func (r *Repository) ItemsMarked(ctx context.Context, items []string) (message.Marks, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT marks FROM marked_items WHERE item IN (SELECT value FROM json_each(?))", list(items))
	if err != nil {
		return 0, errorx.Wrap(err, "read the marks of items")
	}
	defer func() { _ = rows.Close() }()
	var all message.Marks
	for rows.Next() {
		var one message.Marks
		if err := rows.Scan(&one); err != nil {
			return 0, errorx.Wrap(err, "read the marks of items")
		}
		all |= one
	}
	return all, errorx.Wrap(rows.Err(), "read the marks of items")
}
