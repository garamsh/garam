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
	marked, err := r.changed(ctx, // A mark of outside words put on a turn so is not narrow.
		"UPDATE tasks SET writers = CASE WHEN ?3 & ?4 THEN 0 ELSE writers END, marks = marks | ?3 "+
			"WHERE bot = ?1 AND message = ?2", bot, task, marks, message.MarkOutside)
	if err != nil {
		return errorx.Wrap(err, "mark the turn")
	}
	if !marked {
		return message.ErrNoTask
	}
	return nil
}

// MarkWriters implements message.Repository.
func (r *Repository) MarkWriters(ctx context.Context, bot, task string, repository int64) error {
	// The values set are read from the row as it was.
	marked, err := r.changed(ctx,
		"UPDATE tasks SET writers = CASE WHEN marks & ?4 = 0 OR writers = ?3 THEN ?3 ELSE 0 END, "+
			"marks = marks | ?4 WHERE bot = ?1 AND message = ?2", bot, task, repository, message.MarkOutside)
	if err != nil {
		return errorx.Wrap(err, "mark the turn")
	}
	if !marked {
		return message.ErrNoTask
	}
	return nil
}

// TurnBearing implements message.Repository.
func (r *Repository) TurnBearing(ctx context.Context, bot, task string) (message.Bearing, error) {
	var began, took message.Bearing
	err := r.db.QueryRowContext(ctx,
		"SELECT "+messageMarks+", m.writers, t.marks, t.writers FROM tasks t JOIN messages m ON m.id = t.message "+
			"WHERE t.bot = ?1 AND t.message = ?2", bot, task).Scan(&began.Marks, &began.Writers, &took.Marks, &took.Writers)
	if errors.Is(err, sql.ErrNoRows) {
		return message.Bearing{}, message.ErrNoTask
	}
	if err != nil {
		return message.Bearing{}, errorx.Wrap(err, "read the turn's marks")
	}
	return began.And(took), nil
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
