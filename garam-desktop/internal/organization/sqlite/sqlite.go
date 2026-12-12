// Package sqlite keeps the organizations this PC joined in the hub's
// database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the organization.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ organization.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Join implements organization.Repository. The transaction is
// immediate, as store opens the database.
func (r *Repository) Join(ctx context.Context, o organization.Record) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "join the organization")
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx,
		"INSERT INTO organizations (id, name, joined_at) VALUES (?, ?, ?) "+
			"ON CONFLICT (id) DO UPDATE SET name = excluded.name",
		o.ID, o.Name, o.JoinedAt.UnixNano())
	if err == nil {
		_, err = tx.ExecContext(ctx, "UPDATE current_organization SET organization = ?", o.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return errorx.Wrap(err, "join the organization")
	}
	return nil
}

// List implements organization.Repository.
func (r *Repository) List(ctx context.Context) (all []organization.Record, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT o.id, o.name, o.joined_at, COALESCE(o.representative, ''), b.bot "+
			"FROM organizations o LEFT JOIN organization_bots b ON b.organization = o.id "+
			"ORDER BY o.seq, b.bot")
	if err != nil {
		return nil, errorx.Wrap(err, "list the organizations")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var o organization.Record
		var joined int64
		var bot sql.NullString
		if err := rows.Scan(&o.ID, &o.Name, &joined, &o.Representative, &bot); err != nil {
			return nil, errorx.Wrap(err, "list the organizations")
		}
		if n := len(all); n == 0 || all[n-1].ID != o.ID {
			o.JoinedAt = time.Unix(0, joined).UTC()
			all = append(all, o)
		}
		if bot.Valid {
			last := &all[len(all)-1]
			last.Registered = append(last.Registered, bot.String)
		}
	}
	return all, rows.Err()
}

// SetRepresentative implements organization.Repository.
func (r *Repository) SetRepresentative(ctx context.Context, id, bot string) error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE organizations SET representative = NULLIF(?, '') WHERE id = ?", bot, id)
	return changed(result, err, "set the representative bot")
}

// EndRegistered implements organization.Repository.
func (r *Repository) EndRegistered(ctx context.Context, id, bot string) error {
	var joined bool
	err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM organizations WHERE id = ?)", id).Scan(&joined)
	if err != nil {
		return errorx.Wrap(err, "end the registration")
	}
	if !joined {
		return organization.ErrUnknown
	}
	_, err = r.db.ExecContext(ctx, "DELETE FROM organization_bots WHERE organization = ? AND bot = ?", id, bot)
	if err != nil {
		return errorx.Wrap(err, "end the registration")
	}
	return nil
}

// SetRegistered implements organization.Repository.
func (r *Repository) SetRegistered(ctx context.Context, id string, bots []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "show the bots")
	}
	defer func() { _ = tx.Rollback() }()
	var joined bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM organizations WHERE id = ?)", id).Scan(&joined)
	if err != nil {
		return errorx.Wrap(err, "show the bots")
	}
	if !joined {
		return organization.ErrUnknown
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM organization_bots WHERE organization = ?", id)
	for _, bot := range bots {
		if err != nil {
			break
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO organization_bots (organization, bot) VALUES (?, ?)", id, bot)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return errorx.Wrap(err, "show the bots")
	}
	return nil
}

// Leave implements organization.Repository. The current organization
// and the registered bots go with the row, by their foreign keys.
func (r *Repository) Leave(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM organizations WHERE id = ?", id)
	return changed(result, err, "leave the organization")
}

// Current implements organization.Repository.
func (r *Repository) Current(ctx context.Context) (string, error) {
	var current sql.NullString
	err := r.db.QueryRowContext(ctx, "SELECT organization FROM current_organization").Scan(&current)
	if err != nil {
		return "", errorx.Wrap(err, "read the current organization")
	}
	return current.String, nil
}

// SetCurrent implements organization.Repository. The statement keeps
// an id only where it is joined, so no other process's leave comes
// between the check and the write.
func (r *Repository) SetCurrent(ctx context.Context, id string) error {
	if id == "" {
		_, err := r.db.ExecContext(ctx, "UPDATE current_organization SET organization = NULL")
		if err != nil {
			return errorx.Wrap(err, "work on this PC only")
		}
		return nil
	}
	result, err := r.db.ExecContext(ctx,
		"UPDATE current_organization SET organization = ? WHERE EXISTS (SELECT 1 FROM organizations WHERE id = ?)",
		id, id)
	return changed(result, err, "change the current organization")
}

// changed answers err, or ErrUnknown where the statement changed no
// row.
func changed(result sql.Result, err error, what string) error {
	if err != nil {
		return errorx.Wrap(err, what)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return errorx.Wrap(err, what)
	}
	if n == 0 {
		return organization.ErrUnknown
	}
	return nil
}
