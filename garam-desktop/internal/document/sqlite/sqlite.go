// Package sqlite keeps documents in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the document.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ document.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const summaryColumns = "id, title, description, format, author, editor, created_at, changed_at"

// Add implements document.Repository.
func (r *Repository) Add(ctx context.Context, d document.Document) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO documents ("+summaryColumns+", content) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		d.ID, d.Title, d.Description, string(d.Format), d.Author, d.Editor,
		d.CreatedAt.UnixNano(), d.ChangedAt.UnixNano(), d.Content)
	if err != nil {
		return errorx.Wrap(err, "keep the document")
	}
	return nil
}

// List implements document.Repository. It reads no content.
func (r *Repository) List(ctx context.Context) (all []document.Summary, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+summaryColumns+" FROM documents ORDER BY changed_at DESC, seq DESC")
	if err != nil {
		return nil, errorx.Wrap(err, "list the documents")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var s document.Summary
		if err := scanSummary(rows, &s); err != nil {
			return nil, errorx.Wrap(err, "list the documents")
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

// Get implements document.Repository.
func (r *Repository) Get(ctx context.Context, id string) (document.Document, error) {
	return get(ctx, r.db, id)
}

// Update implements document.Repository. The transaction is immediate,
// as store opens the database, so no process writes between its read
// and its write.
func (r *Repository) Update(
	ctx context.Context, id string, change func(*document.Document),
) (document.Document, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return document.Document{}, errorx.Wrap(err, "change the document")
	}
	defer func() { _ = tx.Rollback() }()
	d, err := get(ctx, tx, id)
	if err != nil {
		return document.Document{}, err
	}
	change(&d)
	_, err = tx.ExecContext(ctx,
		"UPDATE documents SET title = ?, description = ?, format = ?, content = ?, editor = ?, changed_at = ? "+
			"WHERE id = ?",
		d.Title, d.Description, string(d.Format), d.Content, d.Editor, d.ChangedAt.UnixNano(), id)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return document.Document{}, errorx.Wrap(err, "change the document")
	}
	return d, nil
}

// Remove implements document.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM documents WHERE id = ?", id)
	if err != nil {
		return errorx.Wrap(err, "remove the document")
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return errorx.Wrap(err, "remove the document")
	}
	if removed == 0 {
		return document.ErrUnknown
	}
	return nil
}

// querier is a database or a transaction on it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func get(ctx context.Context, q querier, id string) (document.Document, error) {
	var d document.Document
	err := scanSummary(q.QueryRowContext(ctx,
		"SELECT "+summaryColumns+", content FROM documents WHERE id = ?", id), &d.Summary, &d.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Document{}, document.ErrUnknown
	}
	if err != nil {
		return document.Document{}, errorx.Wrap(err, "read the document")
	}
	return d, nil
}

// scanSummary reads the summary's columns into s, then the further
// columns into more.
func scanSummary(row interface{ Scan(...any) error }, s *document.Summary, more ...any) error {
	var format string
	var created, changed int64
	err := row.Scan(append([]any{
		&s.ID, &s.Title, &s.Description, &format, &s.Author, &s.Editor, &created, &changed,
	}, more...)...)
	if err != nil {
		return err
	}
	s.Format = document.Format(format)
	s.CreatedAt, s.ChangedAt = time.Unix(0, created).UTC(), time.Unix(0, changed).UTC()
	return nil
}
