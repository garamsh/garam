package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// AddThread implements message.Repository.
func (r *Repository) AddThread(ctx context.Context, t message.Thread) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO threads (id, bot, title, created_at, closed) VALUES (?, ?, ?, ?, ?)",
		t.ID, t.Bot, t.Title, t.CreatedAt.UnixMilli(), t.Closed)
	if err != nil {
		return fmt.Errorf("keep the thread: %w", err)
	}
	return nil
}

const threadColumns = "id, bot, title, created_at, closed"

func scanThread(row interface{ Scan(...any) error }) (message.Thread, error) {
	var t message.Thread
	var at int64
	if err := row.Scan(&t.ID, &t.Bot, &t.Title, &at, &t.Closed); err != nil {
		return t, err
	}
	t.CreatedAt = time.UnixMilli(at).UTC()
	return t, nil
}

// Thread implements message.Repository.
func (r *Repository) Thread(ctx context.Context, id string) (message.Thread, error) {
	t, err := scanThread(r.db.QueryRowContext(ctx, "SELECT "+threadColumns+" FROM threads WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return message.Thread{}, message.ErrThread
	}
	if err != nil {
		return message.Thread{}, fmt.Errorf("read the thread: %w", err)
	}
	return t, nil
}

// Threads implements message.Repository.
func (r *Repository) Threads(ctx context.Context, bot string) (all []message.Thread, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+threadColumns+" FROM threads WHERE bot = ? ORDER BY created_at, rowid", bot)
	if err != nil {
		return nil, fmt.Errorf("list the threads: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return nil, fmt.Errorf("list the threads: %w", err)
		}
		all = append(all, t)
	}
	return all, rows.Err()
}

// RenameThread implements message.Repository.
func (r *Repository) RenameThread(ctx context.Context, id, title string) error {
	return r.changeThread(ctx, "UPDATE threads SET title = ? WHERE id = ?", title, id)
}

// CloseThread implements message.Repository.
func (r *Repository) CloseThread(ctx context.Context, id string) error {
	return r.changeThread(ctx, "UPDATE threads SET closed = 1 WHERE id = ?", id)
}

func (r *Repository) changeThread(ctx context.Context, statement string, args ...any) error {
	result, err := r.db.ExecContext(ctx, statement, args...)
	if err != nil {
		return fmt.Errorf("change the thread: %w", err)
	}
	if n, err := result.RowsAffected(); err == nil && n == 0 {
		return message.ErrThread
	}
	return nil
}
