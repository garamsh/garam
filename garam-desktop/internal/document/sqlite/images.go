package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// PutImage implements document.Repository.
func (r *Repository) PutImage(ctx context.Context, i document.Image, limits document.ImageLimits) error {
	return r.inTx(ctx, "keep the image", func(tx *sql.Tx) error {
		held, err := imagesOf(ctx, tx, i.Document)
		if err != nil {
			return err
		}
		count, size := 1, len(i.Data)
		for _, other := range held {
			if other.ID == i.ID {
				continue
			}
			if !limits.Keep(other) {
				if _, err := tx.ExecContext(ctx, "DELETE FROM canvas_images WHERE document = ? AND id = ?", other.Document, other.ID); err != nil {
					return err
				}
				continue
			}
			count++
			size += len(other.Data)
		}
		if count > limits.Count || size > limits.Bytes {
			return errorx.Wrap(document.ErrImage,
				fmt.Sprintf("a canvas holds at most %d images and %d MiB of them", limits.Count, limits.Bytes>>20))
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO canvas_images (document, id, mime, data, created_at) VALUES (?, ?, ?, ?, ?) "+
				"ON CONFLICT (document, id) DO UPDATE SET mime = excluded.mime, data = excluded.data, created_at = excluded.created_at",
			i.Document, i.ID, i.Mime, i.Data, i.CreatedAt.UnixNano())
		return err
	})
}

// Images implements document.Repository.
func (r *Repository) Images(ctx context.Context, id string) ([]document.Image, error) {
	return imagesOf(ctx, r.db, id)
}

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func imagesOf(ctx context.Context, q rowQuerier, id string) (all []document.Image, err error) {
	rows, err := q.QueryContext(ctx,
		"SELECT document, id, mime, data, created_at FROM canvas_images WHERE document = ? ORDER BY created_at, id", id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the images")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var i document.Image
		var at int64
		if err := rows.Scan(&i.Document, &i.ID, &i.Mime, &i.Data, &at); err != nil {
			return nil, errorx.Wrap(err, "read the images")
		}
		i.CreatedAt = time.Unix(0, at).UTC()
		all = append(all, i)
	}
	return all, rows.Err()
}
