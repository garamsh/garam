// Package sqlite keeps secrets in the hub's database. No value is kept
// here: a secret's value is in the keyring.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the secret.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ secret.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// cloudOf is what is kept of a cloud's key beside the model API it
// speaks, which is kept as its provider: the cloud, and after a slash
// its secret.Secret.Account, where it has one. A version that knows no
// cloud so has the bots wait for the key's value rather than run on the
// owner's login.
func cloudOf(s secret.Secret) string {
	switch {
	case s.Provider == s.Provider.API():
		return ""
	case s.Account != "":
		return string(s.Provider) + "/" + s.Account
	}
	return string(s.Provider)
}

// setCloud has s be the key of the cloud kept beside it, where one is.
func setCloud(s *secret.Secret, cloud string) {
	if cloud == "" {
		return
	}
	provider, account, _ := strings.Cut(cloud, "/")
	s.Provider, s.Account = secret.Provider(provider), account
}

// KeptFromWorkers implements secret.Repository.
func (r *Repository) KeptFromWorkers(ctx context.Context, id string) (_ []string, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT bot FROM bot_worker_items WHERE kind = 'secret' AND item = ? ORDER BY bot", id)
	if err != nil {
		return nil, errorx.Wrap(err, "read who keeps the secret "+id+" from workers")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var bots []string
	for rows.Next() {
		var bot string
		if err := rows.Scan(&bot); err != nil {
			return nil, errorx.Wrap(err, "read who keeps the secret "+id+" from workers")
		}
		bots = append(bots, bot)
	}
	if err := rows.Err(); err != nil {
		return nil, errorx.Wrap(err, "read who keeps the secret "+id+" from workers")
	}
	return bots, nil
}

// SetForWorkers implements secret.Repository.
func (r *Repository) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	query := "INSERT INTO bot_worker_items (bot, kind, item) VALUES (?, 'secret', ?) ON CONFLICT DO NOTHING"
	if on {
		query = "DELETE FROM bot_worker_items WHERE bot = ? AND kind = 'secret' AND item = ?"
	}
	if _, err := r.db.ExecContext(ctx, query, bot, id); err != nil {
		return errorx.Wrap(err, "keep whether workers may be given the secret "+id)
	}
	return nil
}

// Add implements secret.Repository.
func (r *Repository) Add(ctx context.Context, s secret.Secret) error {
	return r.inTx(ctx, "keep the secret "+s.ID, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			"INSERT INTO secrets (id, name, kind, provider, cloud, tokens_per_day) "+
				"SELECT ?, ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM removed_secrets WHERE id = ?) "+
				"ON CONFLICT (id) DO NOTHING",
			s.ID, s.Name, s.Kind, s.Provider.API(), cloudOf(s), s.Limits.TokensPerDay, s.ID)
		if err != nil {
			return err
		}
		added, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if added == 0 {
			return secret.ErrTaken
		}
		return keepSites(ctx, tx, s)
	})
}

// Get implements secret.Repository.
func (r *Repository) Get(ctx context.Context, id string) (secret.Secret, error) {
	s, cloud := secret.Secret{ID: id}, ""
	err := r.db.QueryRowContext(ctx,
		"SELECT name, kind, provider, cloud, tokens_per_day FROM secrets WHERE id = ?", id).
		Scan(&s.Name, &s.Kind, &s.Provider, &cloud, &s.Limits.TokensPerDay)
	if errors.Is(err, sql.ErrNoRows) {
		return secret.Secret{}, secret.ErrNotFound
	}
	if err != nil {
		return secret.Secret{}, errorx.Wrap(err, "read the secret "+id)
	}
	setCloud(&s, cloud)
	if s.Sites, err = r.sites(ctx, id); err != nil {
		return secret.Secret{}, err
	}
	if s.AllowedModels, err = r.models(ctx, id); err != nil {
		return secret.Secret{}, err
	}
	return s, nil
}

// List implements secret.Repository.
func (r *Repository) List(ctx context.Context) (_ []secret.Secret, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, name, kind, provider, cloud, tokens_per_day FROM secrets ORDER BY id")
	if err != nil {
		return nil, errorx.Wrap(err, "read the secrets")
	}
	list := []secret.Secret{}
	for rows.Next() {
		var s secret.Secret
		var cloud string
		if err := rows.Scan(&s.ID, &s.Name, &s.Kind, &s.Provider, &cloud, &s.Limits.TokensPerDay); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read a secret"), rows.Close())
		}
		setCloud(&s, cloud)
		list = append(list, s)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errorx.Wrap(err, "read the secrets")
	}
	for i := range list {
		if list[i].Sites, err = r.sites(ctx, list[i].ID); err != nil {
			return nil, err
		}
		if list[i].AllowedModels, err = r.models(ctx, list[i].ID); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// Change implements secret.Repository. The requests a minute that a
// version before ADR-0444 kept stay as they are, for that version to
// read where it takes over again.
func (r *Repository) Change(ctx context.Context, s secret.Secret) error {
	return r.inTx(ctx, "change the secret "+s.ID, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE secrets SET name = ?, cloud = ?, tokens_per_day = ? WHERE id = ?",
			s.Name, cloudOf(s), s.Limits.TokensPerDay, s.ID)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			return secret.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM secret_sites WHERE secret = ?", s.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM secret_models WHERE secret = ?", s.ID); err != nil {
			return err
		}
		return keepSites(ctx, tx, s)
	})
}

// Remove implements secret.Repository. Its sites go with it.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM secrets WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "remove the secret "+id)
	}
	return nil
}

// sites answers the sites of the secret id, in the order they were
// given.
func (r *Repository) sites(ctx context.Context, id string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT site FROM secret_sites WHERE secret = ? ORDER BY rowid", id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the sites of the secret "+id)
	}
	sites := []string{}
	for rows.Next() {
		var site string
		if err := rows.Scan(&site); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read a site"), rows.Close())
		}
		sites = append(sites, site)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errorx.Wrap(err, "read the sites of the secret "+id)
	}
	return sites, nil
}

// models answers the models the secret id allows, in the order they
// were given.
func (r *Repository) models(ctx context.Context, id string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT model FROM secret_models WHERE secret = ? ORDER BY rowid", id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the models of the secret "+id)
	}
	models := []string{}
	for rows.Next() {
		var model string
		if err := rows.Scan(&model); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read a model"), rows.Close())
		}
		models = append(models, model)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errorx.Wrap(err, "read the models of the secret "+id)
	}
	return models, nil
}

// keepSites keeps s's sites and allowed models in order.
func keepSites(ctx context.Context, tx *sql.Tx, s secret.Secret) error {
	for _, model := range s.AllowedModels {
		if _, err := tx.ExecContext(ctx, "INSERT INTO secret_models (secret, model) VALUES (?, ?)", s.ID, model); err != nil {
			return err
		}
	}
	for _, site := range s.Sites {
		if _, err := tx.ExecContext(ctx, "INSERT INTO secret_sites (secret, site) VALUES (?, ?)", s.ID, site); err != nil {
			return err
		}
	}
	return nil
}

// inTx runs do in a transaction, committed where it answers no error.
// A secret's own sentinel passes as it is; any other error is named by
// what.
func (r *Repository) inTx(ctx context.Context, what string, do func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		if errors.Is(err, secret.ErrTaken) || errors.Is(err, secret.ErrNotFound) {
			return err
		}
		return errorx.Wrap(err, what)
	}
	return errorx.Wrap(tx.Commit(), what)
}
