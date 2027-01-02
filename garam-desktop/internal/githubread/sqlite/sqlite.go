// Package sqlite keeps the picked repositories in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository keeps the picks in db.
type Repository struct {
	db *sql.DB
}

// New returns a Repository over db.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// Picks implements githubread.Repository.
func (r *Repository) Picks(ctx context.Context) ([]githubread.Pick, error) {
	var picks []githubread.Pick
	err := r.each(ctx, "SELECT name, id, merge_on, workflows_on, releases_on FROM github_repositories ORDER BY name", nil, func(row *sql.Rows) error {
		var p githubread.Pick
		err := row.Scan(&p.Repository, &p.ID, &p.Switches.Merge, &p.Switches.Workflows, &p.Switches.Releases)
		picks = append(picks, p)
		return err
	})
	if err != nil {
		return nil, errorx.Wrap(err, "read the picked repositories")
	}
	for i := range picks {
		if err := r.fill(ctx, &picks[i]); err != nil {
			return nil, err
		}
	}
	return picks, nil
}

// fill reads what the owner chose within a pick. No workflow allowed is an
// empty list: a nil one is a choice not made.
func (r *Repository) fill(ctx context.Context, p *githubread.Pick) error {
	err := r.each(ctx, "SELECT slug, bot_id, app_id FROM github_repository_apps WHERE repository = ? ORDER BY slug",
		[]any{p.Repository}, func(row *sql.Rows) error {
			var app githubread.App
			var id sql.NullInt64
			err := row.Scan(&app.Slug, &app.Bot, &id)
			app.ID = id.Int64
			p.Apps = append(p.Apps, app)
			return err
		})
	if err != nil {
		return errorx.Wrap(err, "read the trusted apps")
	}
	p.Workflows = []string{}
	err = r.each(ctx, "SELECT path FROM github_repository_workflows WHERE repository = ? ORDER BY path",
		[]any{p.Repository}, func(row *sql.Rows) error {
			var path string
			err := row.Scan(&path)
			p.Workflows = append(p.Workflows, path)
			return err
		})
	return errorx.Wrap(err, "read the allowed workflows")
}

func (r *Repository) each(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) (err error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Put implements githubread.Repository.
func (r *Repository) Put(ctx context.Context, p githubread.Pick) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "pick a repository")
	}
	defer func() { _ = tx.Rollback() }()
	// What was chosen within the pick before goes with it.
	if _, err := tx.ExecContext(ctx, "DELETE FROM github_repositories WHERE name = ?", p.Repository); err != nil {
		return errorx.Wrap(err, "drop the pick before")
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO github_repositories (name, id, merge_on, workflows_on, releases_on) VALUES (?, ?, ?, ?, ?)",
		p.Repository, p.ID, p.Switches.Merge, p.Switches.Workflows, p.Switches.Releases); err != nil {
		return errorx.Wrap(err, "pick a repository")
	}
	for _, app := range p.Apps {
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO github_repository_apps (repository, slug, bot_id, app_id) VALUES (?, ?, ?, ?)",
			p.Repository, app.Slug, app.Bot, sql.NullInt64{Int64: app.ID, Valid: app.ID != 0}); err != nil {
			return errorx.Wrap(err, "trust an app")
		}
	}
	for _, path := range p.Workflows {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO github_repository_workflows (repository, path) VALUES (?, ?)",
			p.Repository, path); err != nil {
			return errorx.Wrap(err, "allow a workflow")
		}
	}
	return errorx.Wrap(tx.Commit(), "pick a repository")
}

// Delete implements githubread.Repository.
func (r *Repository) Delete(ctx context.Context, repository string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM github_repositories WHERE name = ?", repository)
	return errorx.Wrap(err, "drop a picked repository")
}

// Own implements githubread.Repository.
func (r *Repository) Own(ctx context.Context, bot string, id int64, branch string) (left, pushing string, err error) {
	err = r.db.QueryRowContext(ctx,
		"SELECT left_at, pushing FROM github_own_branches WHERE bot = ? AND repository_id = ? AND branch = ?",
		bot, id, branch).Scan(&left, &pushing)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return left, pushing, errorx.Wrap(err, "read whose branch it is")
}

// SetOwn implements githubread.Repository.
func (r *Repository) SetOwn(ctx context.Context, bot string, id int64, branch, left, pushing string) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO github_own_branches (bot, repository_id, branch, left_at, pushing) VALUES (?, ?, ?, ?, ?) "+
			"ON CONFLICT (bot, repository_id, branch) DO UPDATE SET left_at = excluded.left_at, "+
			"pushing = excluded.pushing",
		bot, id, branch, left, pushing)
	return errorx.Wrap(err, "keep whose branch it is")
}
