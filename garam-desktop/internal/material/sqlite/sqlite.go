// Package sqlite keeps what the bots handled in the hub's database.
package sqlite

import (
	"context"
	"database/sql"

	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the material.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ material.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Add implements material.Repository.
func (r *Repository) Add(ctx context.Context, m material.Record) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO bot_material (bot, kind, item, organization, handled_at) VALUES (?, ?, ?, ?, ?)",
		m.Bot, string(m.Kind), m.Item, m.Organization, m.At.UnixNano())
	if err != nil {
		return errorx.Wrap(err, "keep the organization of what the bot handled")
	}
	return nil
}

// Organizations implements material.Repository.
func (r *Repository) Organizations(ctx context.Context, bot string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT organization FROM bot_material WHERE bot = ? ORDER BY organization", bot)
	if err != nil {
		return nil, errorx.Wrap(err, "read the organizations of what the bot handled")
	}
	defer func() { _ = rows.Close() }()
	var all []string
	for rows.Next() {
		var org string
		if err := rows.Scan(&org); err != nil {
			return nil, errorx.Wrap(err, "read the organizations of what the bot handled")
		}
		all = append(all, org)
	}
	if err := rows.Err(); err != nil {
		return nil, errorx.Wrap(err, "read the organizations of what the bot handled")
	}
	return all, nil
}

// Tagged implements material.Repository.
func (r *Repository) Tagged(ctx context.Context, kind material.Kind) ([]material.Tag, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT DISTINCT item, organization FROM bot_material WHERE kind = ? ORDER BY item, organization", string(kind))
	if err != nil {
		return nil, errorx.Wrap(err, "read the organization of each item bots handled")
	}
	defer func() { _ = rows.Close() }()
	tags := []material.Tag{}
	for rows.Next() {
		var tag material.Tag
		if err := rows.Scan(&tag.Item, &tag.Organization); err != nil {
			return nil, errorx.Wrap(err, "read the organization of each item bots handled")
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, errorx.Wrap(err, "read the organization of each item bots handled")
	}
	return tags, nil
}
