// Package sqlite keeps participants in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Repository is the participant.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ participant.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Add implements participant.Repository.
func (r *Repository) Add(ctx context.Context, p participant.Participant) error {
	result, err := r.db.ExecContext(ctx,
		"INSERT INTO participants (id, kind, name, role, soul) VALUES (?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING",
		p.ID, p.Kind, p.Name, p.Role, p.SOUL)
	if err != nil {
		return fmt.Errorf("keep the participant %q: %w", p.ID, err)
	}
	added, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the participant %q: %w", p.ID, err)
	}
	if added == 0 {
		return participant.ErrTaken
	}
	return nil
}

// Remove implements participant.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM participants WHERE id = ?", id); err != nil {
		return fmt.Errorf("remove the participant %q: %w", id, err)
	}
	return nil
}

// List implements participant.Repository.
func (r *Repository) List(ctx context.Context) (all []participant.Participant, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, kind, name, role, soul FROM participants ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list the participants: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var p participant.Participant
		if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &p.Role, &p.SOUL); err != nil {
			return nil, fmt.Errorf("list the participants: %w", err)
		}
		all = append(all, p)
	}
	return all, rows.Err()
}
