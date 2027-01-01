// Package sqlite keeps the errands' workspaces in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/errand"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the errand.Repository over the hub's database.
type Repository struct{ db *sql.DB }

var _ errand.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

const columns = "name, org, page, bot, bot_name, conversation, errand, run, message, last_run_at, why, stopped_at, day_limits, clean"

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (errand.Workspace, error) {
	var (
		w             errand.Workspace
		last, stopped int64
	)
	if err := s.Scan(&w.Name, &w.Org, &w.Page, &w.Bot, &w.BotName, &w.Conversation, &w.Errand, &w.Run, &w.Message, &last, &w.Why, &stopped, &w.DayLimits, &w.Clean); err != nil {
		return errand.Workspace{}, err
	}
	w.LastRun = time.Unix(0, last).UTC()
	if stopped != 0 {
		w.Stopped = time.Unix(0, stopped).UTC()
	}
	return w, nil
}

// Workspaces implements errand.Repository.
func (r *Repository) Workspaces(ctx context.Context) (all []errand.Workspace, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM errand_workspaces ORDER BY name")
	if err != nil {
		return nil, errorx.Wrap(err, "list the errands' workspaces")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		w, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the errands' workspaces")
		}
		all = append(all, w)
	}
	return all, rows.Err()
}

// Workspace implements errand.Repository.
func (r *Repository) Workspace(ctx context.Context, name string) (errand.Workspace, bool, error) {
	w, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM errand_workspaces WHERE name = ?", name))
	if errors.Is(err, sql.ErrNoRows) {
		return errand.Workspace{}, false, nil
	}
	if err != nil {
		return errand.Workspace{}, false, errorx.Wrap(err, "read the errand's workspace")
	}
	return w, true, nil
}

// Keep implements errand.Repository.
func (r *Repository) Keep(ctx context.Context, w errand.Workspace) error {
	var stopped int64
	if !w.Stopped.IsZero() {
		stopped = w.Stopped.UnixNano()
	}
	_, err := r.db.ExecContext(ctx, "INSERT INTO errand_workspaces ("+columns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) "+
		"ON CONFLICT (name) DO UPDATE SET bot_name = excluded.bot_name, errand = excluded.errand, run = excluded.run, "+
		"message = excluded.message, last_run_at = excluded.last_run_at, why = excluded.why, "+
		"stopped_at = excluded.stopped_at, day_limits = excluded.day_limits, clean = excluded.clean",
		w.Name, w.Org, w.Page, w.Bot, w.BotName, w.Conversation, w.Errand, w.Run, w.Message, w.LastRun.UnixNano(), w.Why, stopped, w.DayLimits, w.Clean)
	if err != nil {
		return errorx.Wrap(err, "keep the errand's workspace")
	}
	return nil
}

// Forget implements errand.Repository.
func (r *Repository) Forget(ctx context.Context, name string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM errand_workspaces WHERE name = ?", name); err != nil {
		return errorx.Wrap(err, "forget the errand's workspace")
	}
	return nil
}

// Passages implements errand.Repository.
func (r *Repository) Passages(ctx context.Context, name string) (all []errand.Passage, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, question, skill, text, let FROM errand_passages WHERE workspace = ? ORDER BY id", name)
	if err != nil {
		return nil, errorx.Wrap(err, "read the errand's passages")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var p errand.Passage
		if err := rows.Scan(&p.ID, &p.Question, &p.Skill, &p.Text, &p.Let); err != nil {
			return nil, errorx.Wrap(err, "read the errand's passages")
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// AddPassage implements errand.Repository.
func (r *Repository) AddPassage(ctx context.Context, name string, p errand.Passage) (int64, error) {
	added, err := r.db.ExecContext(ctx, "INSERT INTO errand_passages (workspace, question, skill, text, let) VALUES (?, ?, ?, ?, ?)",
		name, p.Question, p.Skill, p.Text, p.Let)
	if err != nil {
		return 0, errorx.Wrap(err, "keep the errand's passage")
	}
	id, err := added.LastInsertId()
	if err != nil {
		return 0, errorx.Wrap(err, "keep the errand's passage")
	}
	return id, nil
}

// AskPassage implements errand.Repository.
func (r *Repository) AskPassage(ctx context.Context, id int64, question string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE errand_passages SET question = ? WHERE id = ?", question, id); err != nil {
		return errorx.Wrap(err, "keep the question about a passage")
	}
	return nil
}

// LetPassage implements errand.Repository.
func (r *Repository) LetPassage(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE errand_passages SET let = 1 WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "keep the owner's answer")
	}
	return nil
}
