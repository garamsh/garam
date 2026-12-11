package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

const copyColumns = "id, document, author, version, note, state, decided_by, created_at, changed_at, decided_at"

// AddCopy implements document.Repository.
func (r *Repository) AddCopy(ctx context.Context, c document.Copy) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO document_copies ("+copyColumns+", content) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		c.ID, c.Document, c.Author, c.Version, c.Note, string(c.State), c.DecidedBy,
		c.CreatedAt.UnixNano(), c.ChangedAt.UnixNano(), nanos(c.DecidedAt), c.Content)
	if err != nil {
		return errorx.Wrap(err, "keep the draft copy")
	}
	return nil
}

// Copies implements document.Repository. It reads no content.
func (r *Repository) Copies(ctx context.Context, id string) (all []document.Copy, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+copyColumns+" FROM document_copies WHERE document = ? AND state = 'open' ORDER BY seq", id)
	if err != nil {
		return nil, errorx.Wrap(err, "list the draft copies")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []document.Copy{}
	for rows.Next() {
		var c document.Copy
		if err := scanCopy(rows, &c); err != nil {
			return nil, errorx.Wrap(err, "list the draft copies")
		}
		all = append(all, c)
	}
	return all, rows.Err()
}

// Copy implements document.Repository.
func (r *Repository) Copy(ctx context.Context, id string) (document.Copy, error) {
	return getCopy(ctx, r.db, id)
}

// ChangeCopy implements document.Repository.
func (r *Repository) ChangeCopy(
	ctx context.Context, id string, change func(*document.Copy) error,
) (document.Copy, error) {
	var c document.Copy
	err := r.inTx(ctx, "change the draft copy", func(tx *sql.Tx) error {
		var err error
		if c, err = getCopy(ctx, tx, id); err != nil {
			return err
		}
		if err := change(&c); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE document_copies SET version = ?, content = ?, note = ?, changed_at = ? WHERE id = ?",
			c.Version, c.Content, c.Note, c.ChangedAt.UnixNano(), id)
		return err
	})
	return c, err
}

func getCopy(ctx context.Context, q querier, id string) (document.Copy, error) {
	var c document.Copy
	err := scanCopy(q.QueryRowContext(ctx,
		"SELECT "+copyColumns+", content FROM document_copies WHERE id = ?", id), &c, &c.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Copy{}, document.ErrUnknownCopy
	}
	if err != nil {
		return document.Copy{}, errorx.Wrap(err, "read the draft copy")
	}
	return c, nil
}

func scanCopy(row interface{ Scan(...any) error }, c *document.Copy, more ...any) error {
	var state string
	var created, changed, decided int64
	err := row.Scan(append([]any{
		&c.ID, &c.Document, &c.Author, &c.Version, &c.Note, &state, &c.DecidedBy, &created, &changed, &decided,
	}, more...)...)
	if err != nil {
		return err
	}
	c.State, c.CreatedAt, c.ChangedAt, c.DecidedAt = document.State(state), unix(created), unix(changed), unix(decided)
	return nil
}
