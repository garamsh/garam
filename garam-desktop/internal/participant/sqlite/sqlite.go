// Package sqlite keeps participants in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

// lockRetry is how long a held lock is left before it is asked for again.
const lockRetry = 20 * time.Millisecond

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
	return add(ctx, r.db, p)
}

// AddBot implements participant.Repository.
func (r *Repository) AddBot(ctx context.Context, p participant.Participant, d participant.Declaration) error {
	return r.keepBot(ctx, "", p, d)
}

// Redeclare implements participant.Repository.
func (r *Repository) Redeclare(
	ctx context.Context, from string, p participant.Participant, d participant.Declaration,
) error {
	return r.keepBot(ctx, from, p, d)
}

// keepBot adds p with its pending Bot, in place of the pending Bot of
// from where one is named.
func (r *Repository) keepBot(
	ctx context.Context, from string, p participant.Participant, d participant.Declaration,
) (err error) {
	declaration, err := json.Marshal(d)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("keep the Bot of %q", p.ID))
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, fmt.Sprintf("keep the participant %q", p.ID))
	}
	defer func() {
		if rollbackErr := tx.Rollback(); !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()
	if err := add(ctx, tx, p); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO pending_declarations (participant, declaration) VALUES (?, ?)", p.ID, declaration); err != nil {
		return errorx.Wrap(err, fmt.Sprintf("keep the Bot of %q", p.ID))
	}
	if from != "" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM pending_declarations WHERE participant = ?", from); err != nil {
			return errorx.Wrap(err, fmt.Sprintf("forget the pending Bot of %q", from))
		}
	}
	if err := tx.Commit(); err != nil {
		return errorx.Wrap(err, fmt.Sprintf("keep the participant %q", p.ID))
	}
	return nil
}

// Pending implements participant.Repository.
func (r *Repository) Pending(ctx context.Context) (all []participant.Declaration, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT declaration FROM pending_declarations ORDER BY participant")
	if err != nil {
		return nil, errorx.Wrap(err, "list the pending Bots")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var (
			declaration []byte
			d           participant.Declaration
		)
		if err := rows.Scan(&declaration); err != nil {
			return nil, errorx.Wrap(err, "list the pending Bots")
		}
		if err := json.Unmarshal(declaration, &d); err != nil {
			return nil, errorx.Wrap(err, "read a pending Bot")
		}
		all = append(all, d)
	}
	return all, rows.Err()
}

// Declared implements participant.Repository.
func (r *Repository) Declared(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM pending_declarations WHERE participant = ?", id); err != nil {
		return errorx.Wrap(err, fmt.Sprintf("forget the pending Bot of %q", id))
	}
	return nil
}

// Lock implements participant.Repository with an advisory lock on a
// file beside the database, which the system drops with its process. A
// held lock is asked for again until ctx is done, since flock waits
// without one.
func (r *Repository) Lock(ctx context.Context) (func() error, error) {
	var (
		seq        int
		name, path string
	)
	if err := r.db.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &path); err != nil {
		return nil, errorx.Wrap(err, "find the database")
	}
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errorx.Wrap(err, "lock the participants")
	}
	for {
		held, err := tryLock(file)
		if err == nil && !held {
			return file.Close, nil
		}
		if held {
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-time.After(lockRetry):
				continue
			}
		}
		return nil, errors.Join(errorx.Wrap(err, "lock the participants"), file.Close())
	}
}

// execer is the database or a transaction of it.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func add(ctx context.Context, db execer, p participant.Participant) error {
	result, err := db.ExecContext(ctx,
		"INSERT INTO participants (id, kind, name, role, harness, look, workspace_kind) SELECT ?, ?, ?, ?, ?, ?, ? "+
			"WHERE NOT EXISTS (SELECT 1 FROM groups WHERE id = ?) ON CONFLICT (id) DO NOTHING",
		p.ID, p.Kind, p.Name, p.Role, p.Harness, p.Look, p.WorkspaceKind, p.ID)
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

// SetHarness implements participant.Repository.
func (r *Repository) SetHarness(ctx context.Context, id, harness string) error {
	result, err := r.db.ExecContext(ctx, "UPDATE participants SET harness = ? WHERE id = ?", harness, id)
	if err != nil {
		return fmt.Errorf("keep the engine of %q: %w", id, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the engine of %q: %w", id, err)
	}
	if changed == 0 {
		return participant.ErrUnknown
	}
	return nil
}

// SetName implements participant.Repository.
func (r *Repository) SetName(ctx context.Context, id, name string) error {
	result, err := r.db.ExecContext(ctx, "UPDATE participants SET name = ? WHERE id = ?", name, id)
	if err != nil {
		return fmt.Errorf("keep the name of %q: %w", id, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the name of %q: %w", id, err)
	}
	if changed == 0 {
		return participant.ErrUnknown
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
	rows, err := r.db.QueryContext(ctx, "SELECT id, kind, name, role, harness, look, workspace_kind FROM participants ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list the participants: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var p participant.Participant
		if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &p.Role, &p.Harness, &p.Look, &p.WorkspaceKind); err != nil {
			return nil, fmt.Errorf("list the participants: %w", err)
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// Get implements participant.Repository.
func (r *Repository) Get(ctx context.Context, id string) (participant.Participant, error) {
	p := participant.Participant{ID: id}
	err := r.db.QueryRowContext(ctx, "SELECT kind, name, role, harness, look, workspace_kind FROM participants WHERE id = ?", id).
		Scan(&p.Kind, &p.Name, &p.Role, &p.Harness, &p.Look, &p.WorkspaceKind)
	if errors.Is(err, sql.ErrNoRows) {
		return participant.Participant{}, participant.ErrUnknown
	}
	if err != nil {
		return participant.Participant{}, fmt.Errorf("read the participant %q: %w", id, err)
	}
	return p, nil
}

// SetLook implements participant.Repository.
func (r *Repository) SetLook(ctx context.Context, id, look string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE participants SET look = ? WHERE id = ?", look, id); err != nil {
		return fmt.Errorf("keep the look of %q: %w", id, err)
	}
	return nil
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

// Groups implements participant.Repository.
func (r *Repository) Groups(ctx context.Context) ([]participant.Group, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id FROM groups ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list the groups: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errors.Join(fmt.Errorf("list the groups: %w", err), rows.Close())
		}
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("list the groups: %w", err)
	}
	all := []participant.Group{}
	for _, id := range ids {
		g, err := r.Group(ctx, id)
		if err != nil {
			return nil, err
		}
		all = append(all, g)
	}
	return all, nil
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

// SetWorkspaceKind implements participant.Repository.
func (r *Repository) SetWorkspaceKind(ctx context.Context, id string, kind participant.WorkspaceKind) error {
	result, err := r.db.ExecContext(ctx, "UPDATE participants SET workspace_kind = ? WHERE id = ?", string(kind), id)
	if err != nil {
		return fmt.Errorf("keep the workspace kind of %q: %w", id, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the workspace kind of %q: %w", id, err)
	}
	if changed == 0 {
		return participant.ErrUnknown
	}
	return nil
}

// WorkspaceDefault implements participant.Repository.
func (r *Repository) WorkspaceDefault(ctx context.Context) (participant.WorkspaceKind, error) {
	var kind string
	if err := r.db.QueryRowContext(ctx, "SELECT kind FROM workspace_default WHERE id = 1").Scan(&kind); err != nil {
		return "", fmt.Errorf("read the default workspace kind: %w", err)
	}
	return participant.WorkspaceKind(kind), nil
}

// SetWorkspaceDefault implements participant.Repository.
func (r *Repository) SetWorkspaceDefault(ctx context.Context, kind participant.WorkspaceKind) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE workspace_default SET kind = ? WHERE id = 1", string(kind)); err != nil {
		return fmt.Errorf("keep the default workspace kind: %w", err)
	}
	return nil
}
