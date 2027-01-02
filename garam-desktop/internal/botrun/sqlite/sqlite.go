// Package sqlite keeps the runs of this PC's bots in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the botrun.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ botrun.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

const columns = "turn, apart, bot, organization, slug, request, after_run, run, by_person, outside, stopping, renewed_at, rows, lane, split_from"

// Keep implements botrun.Repository.
func (r *Repository) Keep(ctx context.Context, run botrun.Run) error {
	var renewed int64
	if !run.Renewed.IsZero() {
		renewed = run.Renewed.UnixMilli()
	}
	_, err := r.db.ExecContext(ctx, "INSERT INTO bot_runs ("+columns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) "+
		"ON CONFLICT (turn) DO UPDATE SET request = excluded.request, after_run = excluded.after_run, run = excluded.run, "+
		"outside = excluded.outside, stopping = excluded.stopping, renewed_at = excluded.renewed_at",
		run.Turn, run.Apart, run.Bot, run.Organization, run.Slug, run.Request, run.After, run.ID, run.ByPerson, run.Outside,
		run.Stopping, renewed, strings.Join(run.Rows, " "), run.Lane, run.SplitFrom)
	return errorx.Wrap(err, "keep the bot's run", errorx.KindInternal)
}

// Of implements botrun.Repository.
func (r *Repository) Of(ctx context.Context, bot, turn string) (botrun.Run, bool, error) {
	all, err := r.list(ctx, "WHERE bot = ? AND turn = ?", bot, turn)
	if err != nil || len(all) == 0 {
		return botrun.Run{}, false, err
	}
	return all[0], true, nil
}

// Open implements botrun.Repository.
func (r *Repository) Open(ctx context.Context) ([]botrun.Run, error) {
	return r.list(ctx, "ORDER BY seq")
}

// Leave implements botrun.Repository. Keep writes over no such mark.
func (r *Repository) Leave(ctx context.Context, bot, turn string) error {
	_, err := r.db.ExecContext(ctx, "UPDATE bot_runs SET leaving = 1 WHERE bot = ? AND turn = ?", bot, turn)
	return errorx.Wrap(err, "keep that the bot's run is to end", errorx.KindInternal)
}

// Drop implements botrun.Repository.
func (r *Repository) Drop(ctx context.Context, turn string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM bot_runs WHERE turn = ?", turn)
	return errorx.Wrap(err, "drop the bot's run", errorx.KindInternal)
}

func (r *Repository) list(ctx context.Context, where string, args ...any) (all []botrun.Run, err error) {
	defer func() { err = errorx.Wrap(err, "read the bots' runs", errorx.KindInternal) }()
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+", leaving FROM bot_runs "+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var run botrun.Run
		var renewed int64
		var of string
		if err := rows.Scan(&run.Turn, &run.Apart, &run.Bot, &run.Organization, &run.Slug, &run.Request, &run.After, &run.ID,
			&run.ByPerson, &run.Outside, &run.Stopping, &renewed, &of, &run.Lane, &run.SplitFrom, &run.Leaving); err != nil {
			return nil, err
		}
		if renewed != 0 {
			run.Renewed = time.UnixMilli(renewed).UTC()
		}
		if of != "" {
			run.Rows = strings.Fields(of)
		}
		all = append(all, run)
	}
	return all, rows.Err()
}
