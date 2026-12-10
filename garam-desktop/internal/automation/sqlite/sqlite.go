// Package sqlite keeps automations in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the automation.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ automation.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const selected = "SELECT id, bot, schedule, text, enabled, since, last_fired_at FROM automations "

// Add implements automation.Repository.
func (r *Repository) Add(ctx context.Context, a automation.Automation) error {
	schedule, err := json.Marshal(a.Schedule)
	if err != nil {
		return errorx.Wrap(err, "keep the automation")
	}
	_, err = r.db.ExecContext(ctx,
		"INSERT INTO automations (id, bot, schedule, text, enabled, since, last_fired_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		a.ID, a.Bot, string(schedule), a.Text, a.On, a.Since.UnixNano(), nanos(a.LastFiredAt))
	if err != nil {
		return errorx.Wrap(err, "keep the automation")
	}
	return nil
}

// List implements automation.Repository.
func (r *Repository) List(ctx context.Context) (all []automation.Automation, err error) {
	rows, err := r.db.QueryContext(ctx, selected+"ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the automations")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the automations")
		}
		all = append(all, a)
	}
	return all, rows.Err()
}

// Update implements automation.Repository. The transaction is immediate,
// as store opens the database, so no process writes between its read and
// its write.
func (r *Repository) Update(
	ctx context.Context, id string, change func(*automation.Automation) bool,
) (automation.Automation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return automation.Automation{}, errorx.Wrap(err, "change the automation")
	}
	defer func() { _ = tx.Rollback() }()
	a, err := scan(tx.QueryRowContext(ctx, selected+"WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return automation.Automation{}, automation.ErrUnknown
	}
	if err != nil {
		return automation.Automation{}, errorx.Wrap(err, "read the automation")
	}
	if !change(&a) {
		return a, nil
	}
	schedule, err := json.Marshal(a.Schedule)
	if err != nil {
		return automation.Automation{}, errorx.Wrap(err, "change the automation")
	}
	_, err = tx.ExecContext(ctx,
		"UPDATE automations SET bot = ?, schedule = ?, text = ?, enabled = ?, since = ?, last_fired_at = ? "+
			"WHERE id = ?",
		a.Bot, string(schedule), a.Text, a.On, a.Since.UnixNano(), nanos(a.LastFiredAt), id)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return automation.Automation{}, errorx.Wrap(err, "change the automation")
	}
	return a, nil
}

// Remove implements automation.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM automations WHERE id = ?", id)
	if err != nil {
		return errorx.Wrap(err, "remove the automation")
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return errorx.Wrap(err, "remove the automation")
	}
	if removed == 0 {
		return automation.ErrUnknown
	}
	return nil
}

// scan reads the columns of one automation.
func scan(row interface{ Scan(...any) error }) (automation.Automation, error) {
	var a automation.Automation
	var schedule string
	var since int64
	var lastFired sql.NullInt64
	if err := row.Scan(&a.ID, &a.Bot, &schedule, &a.Text, &a.On, &since, &lastFired); err != nil {
		return automation.Automation{}, err
	}
	if err := json.Unmarshal([]byte(schedule), &a.Schedule); err != nil {
		return automation.Automation{}, errorx.Wrap(err, "read the schedule of "+a.ID)
	}
	a.Since = time.Unix(0, since).UTC()
	if lastFired.Valid {
		at := time.Unix(0, lastFired.Int64).UTC()
		a.LastFiredAt = &at
	}
	return a, nil
}

func nanos(t *time.Time) sql.NullInt64 {
	if t == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: t.UnixNano(), Valid: true}
}
