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
func (r *Repository) Picks(ctx context.Context) (picks []githubread.Pick, err error) {
	rows, err := r.db.QueryContext(ctx, `SELECT r.name, r.id, a.app FROM github_repositories r
		LEFT JOIN github_repository_apps a ON a.repository = r.name ORDER BY r.name, a.app`)
	if err != nil {
		return nil, errorx.Wrap(err, "read the picked repositories")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var (
			name string
			id   int64
			app  sql.NullString
		)
		if err := rows.Scan(&name, &id, &app); err != nil {
			return nil, errorx.Wrap(err, "read a picked repository")
		}
		if len(picks) == 0 || picks[len(picks)-1].Repository != name {
			picks = append(picks, githubread.Pick{Repository: name, ID: id, Workflows: []string{}})
		}
		if app.Valid {
			last := &picks[len(picks)-1]
			last.Apps = append(last.Apps, app.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, errorx.Wrap(err, "read the picked repositories")
	}
	for i := range picks {
		if picks[i].Workflows, err = r.workflows(ctx, picks[i].Repository); err != nil {
			return nil, err
		}
	}
	return picks, nil
}

// workflows reads the paths allowed in repository, none of them nil: a
// nil list is one the owner has not chosen.
func (r *Repository) workflows(ctx context.Context, repository string) (paths []string, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT path FROM github_repository_workflows WHERE repository = ? ORDER BY path", repository)
	if err != nil {
		return nil, errorx.Wrap(err, "read the allowed workflows")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	paths = []string{}
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, errorx.Wrap(err, "read an allowed workflow")
		}
		paths = append(paths, path)
	}
	return paths, errorx.Wrap(rows.Err(), "read the allowed workflows")
}

// Put implements githubread.Repository.
func (r *Repository) Put(ctx context.Context, p githubread.Pick) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "pick a repository")
	}
	defer func() { _ = tx.Rollback() }()
	// The apps and workflows of the pick before go with it.
	if _, err := tx.ExecContext(ctx, "DELETE FROM github_repositories WHERE name = ?", p.Repository); err != nil {
		return errorx.Wrap(err, "drop the pick before")
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO github_repositories (name, id) VALUES (?, ?)", p.Repository, p.ID); err != nil {
		return errorx.Wrap(err, "pick a repository")
	}
	for _, app := range p.Apps {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO github_repository_apps (repository, app) VALUES (?, ?)",
			p.Repository, app); err != nil {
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
