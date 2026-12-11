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

const summaryColumns = "id, title, description, format, ifnull(folder, ''), author, editor, version, " +
	"created_at, changed_at"

// Add implements document.Repository.
func (r *Repository) Add(ctx context.Context, d document.Document, first document.Version, state []byte) error {
	return r.inTx(ctx, "keep the document", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"INSERT INTO documents (id, title, description, format, folder, author, editor, version, "+
				"created_at, changed_at, content, state) VALUES (?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?)",
			d.ID, d.Title, d.Description, string(d.Format), d.Folder, d.Author, d.Editor, d.Version,
			d.CreatedAt.UnixNano(), d.ChangedAt.UnixNano(), d.Content, state)
		if err != nil {
			return err
		}
		return addVersion(ctx, tx, d.ID, first)
	})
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
	var d document.Document
	err := scanSummary(r.db.QueryRowContext(ctx,
		"SELECT "+summaryColumns+", content FROM documents WHERE id = ?", id), &d.Summary, &d.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Document{}, document.ErrUnknown
	}
	if err != nil {
		return document.Document{}, errorx.Wrap(err, "read the document")
	}
	return d, nil
}

// Remove implements document.Repository. What is kept of the document
// goes with it.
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

// Head implements document.Repository.
func (r *Repository) Head(ctx context.Context, id string) (document.Head, error) {
	return head(ctx, r.db, id)
}

// Live implements document.Repository, reading the state and the
// updates in one transaction, so a compaction between the two loses
// nothing.
func (r *Repository) Live(ctx context.Context, id string) (document.Live, error) {
	var live document.Live
	err := r.inTx(ctx, "read the document's state", func(tx *sql.Tx) error {
		var err error
		if live.Head, err = head(ctx, tx, id); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT state FROM documents WHERE id = ?", id).
			Scan(&live.State); err != nil {
			return err
		}
		live.Updates, err = updates(ctx, tx, id)
		return err
	})
	return live, err
}

func updates(ctx context.Context, tx *sql.Tx, id string) (all [][]byte, err error) {
	rows, err := tx.QueryContext(ctx, "SELECT data FROM document_updates WHERE document = ? ORDER BY seq", id)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var u []byte
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		all = append(all, u)
	}
	return all, rows.Err()
}

// Write implements document.Repository. The transaction is immediate,
// as store opens the database, so no process writes between its read
// of the revision and its write.
func (r *Repository) Write(ctx context.Context, w document.Write) (int64, error) {
	var revision int64
	err := r.inTx(ctx, "keep the document's change", func(tx *sql.Tx) error {
		var err error
		if revision, err = advance(ctx, tx, w.Document, w.Revision); err != nil {
			return err
		}
		if w.Update != nil {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO document_updates (document, data) VALUES (?, ?)", w.Document, w.Update); err != nil {
				return err
			}
		}
		if w.Pending != "" || w.Settle || w.Version != nil {
			pending := w.Pending
			if w.Settle || w.Version != nil {
				pending = ""
			}
			if _, err := tx.ExecContext(ctx,
				"UPDATE documents SET pending = ? WHERE id = ?", pending, w.Document); err != nil {
				return err
			}
		}
		if v := w.Version; v != nil {
			if err := addVersion(ctx, tx, w.Document, *v); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				"UPDATE documents SET title = ?, description = ?, format = ?, content = ?, editor = ?, "+
					"version = ?, changed_at = ? WHERE id = ?",
				v.Title, v.Description, string(v.Format), v.Content, v.Author, v.Number, v.At.UnixNano(),
				w.Document); err != nil {
				return err
			}
		}
		if w.Decision != nil {
			return decide(ctx, tx, *w.Decision)
		}
		return nil
	})
	return revision, err
}

// Compact implements document.Repository.
func (r *Repository) Compact(ctx context.Context, id string, revision int64, state []byte) (int64, error) {
	var next int64
	err := r.inTx(ctx, "compact the document's state", func(tx *sql.Tx) error {
		var err error
		if next, err = advance(ctx, tx, id, revision); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE documents SET state = ? WHERE id = ?", state, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM document_updates WHERE document = ?", id)
		return err
	})
	return next, err
}

// advance moves the document's revision on from revision, or answers
// ErrStale where it is no longer there.
func advance(ctx context.Context, tx *sql.Tx, id string, revision int64) (int64, error) {
	result, err := tx.ExecContext(ctx,
		"UPDATE documents SET revision = revision + 1 WHERE id = ? AND revision = ?", id, revision)
	if err != nil {
		return 0, err
	}
	moved, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if moved == 0 {
		if _, err := head(ctx, tx, id); err != nil {
			return 0, err
		}
		return 0, document.ErrStale
	}
	return revision + 1, nil
}

// querier is a database or a transaction on it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func head(ctx context.Context, q querier, id string) (document.Head, error) {
	var h document.Head
	err := q.QueryRowContext(ctx, "SELECT revision, version, pending FROM documents WHERE id = ?", id).
		Scan(&h.Revision, &h.Latest, &h.Pending)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Head{}, document.ErrUnknown
	}
	if err != nil {
		return document.Head{}, errorx.Wrap(err, "read the document")
	}
	return h, nil
}

// inTx runs step in a transaction and commits it, or rolls it back
// where step fails. A domain error step answers is answered as it is;
// any other is wrapped as doing what.
func (r *Repository) inTx(ctx context.Context, doing string, step func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, doing)
	}
	defer func() { _ = tx.Rollback() }()
	if err := step(tx); err != nil {
		if errorx.KindOf(err) != errorx.KindUnknown {
			return err
		}
		return errorx.Wrap(err, doing)
	}
	if err := tx.Commit(); err != nil {
		return errorx.Wrap(err, doing)
	}
	return nil
}

// scanSummary reads the summary's columns into s, then the further
// columns into more.
func scanSummary(row interface{ Scan(...any) error }, s *document.Summary, more ...any) error {
	var format string
	var created, changed int64
	err := row.Scan(append([]any{
		&s.ID, &s.Title, &s.Description, &format, &s.Folder, &s.Author, &s.Editor, &s.Version,
		&created, &changed,
	}, more...)...)
	if err != nil {
		return err
	}
	s.Format = document.Format(format)
	s.CreatedAt, s.ChangedAt = unix(created), unix(changed)
	return nil
}

// unix is a time kept as nanoseconds since the epoch, zero for none.
func unix(nanoseconds int64) time.Time {
	if nanoseconds == 0 {
		return time.Time{}
	}
	return time.Unix(0, nanoseconds).UTC()
}

// nanos is t as it is kept, zero for none.
func nanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}
