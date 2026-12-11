package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

const versionColumns = "number, kind, author, from_participant, source, undoes, at, title, description, format"

// Versions implements document.Repository. It reads no content.
func (r *Repository) Versions(ctx context.Context, id string) (all []document.Version, err error) {
	if _, err := r.Head(ctx, id); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+versionColumns+" FROM document_versions WHERE document = ? ORDER BY number", id)
	if err != nil {
		return nil, errorx.Wrap(err, "list the document's versions")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var v document.Version
		if err := scanVersion(rows, &v); err != nil {
			return nil, errorx.Wrap(err, "list the document's versions")
		}
		all = append(all, v)
	}
	return all, rows.Err()
}

// Version implements document.Repository.
func (r *Repository) Version(ctx context.Context, id string, number int) (document.Version, error) {
	if _, err := r.Head(ctx, id); err != nil {
		return document.Version{}, err
	}
	var v document.Version
	err := scanVersion(r.db.QueryRowContext(ctx,
		"SELECT "+versionColumns+", content FROM document_versions WHERE document = ? AND number = ?",
		id, number), &v, &v.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Version{}, document.ErrUnknownVersion
	}
	if err != nil {
		return document.Version{}, errorx.Wrap(err, "read the document's version")
	}
	return v, nil
}

func addVersion(ctx context.Context, tx *sql.Tx, id string, v document.Version) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO document_versions (document, "+versionColumns+", content) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, v.Number, string(v.Kind), v.Author, v.From, v.Source, v.Undoes, v.At.UnixNano(),
		v.Title, v.Description, string(v.Format), v.Content)
	return err
}

func scanVersion(row interface{ Scan(...any) error }, v *document.Version, more ...any) error {
	var kind, format string
	var at int64
	err := row.Scan(append([]any{
		&v.Number, &kind, &v.Author, &v.From, &v.Source, &v.Undoes, &at, &v.Title, &v.Description, &format,
	}, more...)...)
	if err != nil {
		return err
	}
	v.Kind, v.Format, v.At = document.Kind(kind), document.Format(format), unix(at)
	return nil
}
