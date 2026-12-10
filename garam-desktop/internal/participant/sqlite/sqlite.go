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
		"INSERT INTO participants (id, kind, name, role, soul) SELECT ?, ?, ?, ?, ? "+
			"WHERE NOT EXISTS (SELECT 1 FROM groups WHERE id = ?) ON CONFLICT (id) DO NOTHING",
		p.ID, p.Kind, p.Name, p.Role, p.SOUL, p.ID)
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

// Get implements participant.Repository.
func (r *Repository) Get(ctx context.Context, id string) (participant.Participant, error) {
	p := participant.Participant{ID: id}
	err := r.db.QueryRowContext(ctx, "SELECT kind, name, role, soul FROM participants WHERE id = ?", id).
		Scan(&p.Kind, &p.Name, &p.Role, &p.SOUL)
	if errors.Is(err, sql.ErrNoRows) {
		return participant.Participant{}, participant.ErrUnknown
	}
	if err != nil {
		return participant.Participant{}, fmt.Errorf("read the participant %q: %w", id, err)
	}
	return p, nil
}

// AddGroup implements participant.Repository.
func (r *Repository) AddGroup(ctx context.Context, g participant.Group) (err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("keep the group %q: %w", g.ID, err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()
	result, err := tx.ExecContext(ctx,
		"INSERT INTO groups (id, name, lead) SELECT ?, ?, ? "+
			"WHERE NOT EXISTS (SELECT 1 FROM participants WHERE id = ?) ON CONFLICT (id) DO NOTHING",
		g.ID, g.Name, g.Lead, g.ID)
	if err != nil {
		return fmt.Errorf("keep the group %q: %w", g.ID, err)
	}
	added, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the group %q: %w", g.ID, err)
	}
	if added == 0 {
		return participant.ErrTaken
	}
	for _, member := range g.Members {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO group_members (group_id, participant) VALUES (?, ?)", g.ID, member); err != nil {
			return fmt.Errorf("keep %q in the group %q: %w", member, g.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("keep the group %q: %w", g.ID, err)
	}
	return nil
}

// Group implements participant.Repository.
func (r *Repository) Group(ctx context.Context, id string) (g participant.Group, err error) {
	g.ID = id
	err = r.db.QueryRowContext(ctx, "SELECT name, lead FROM groups WHERE id = ?", id).Scan(&g.Name, &g.Lead)
	if errors.Is(err, sql.ErrNoRows) {
		return participant.Group{}, participant.ErrUnknown
	}
	if err != nil {
		return participant.Group{}, fmt.Errorf("read the group %q: %w", id, err)
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT participant FROM group_members WHERE group_id = ? ORDER BY participant", id)
	if err != nil {
		return participant.Group{}, fmt.Errorf("read the group %q: %w", id, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var member string
		if err := rows.Scan(&member); err != nil {
			return participant.Group{}, fmt.Errorf("read the group %q: %w", id, err)
		}
		g.Members = append(g.Members, member)
	}
	return g, rows.Err()
}

// Leads implements participant.Repository.
func (r *Repository) Leads(ctx context.Context, lead, member string) (bool, error) {
	var leads bool
	err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM groups g JOIN group_members m ON m.group_id = g.id "+
			"WHERE g.lead = ? AND m.participant = ?)", lead, member).Scan(&leads)
	if err != nil {
		return false, fmt.Errorf("read whether %q leads %q: %w", lead, member, err)
	}
	return leads, nil
}
