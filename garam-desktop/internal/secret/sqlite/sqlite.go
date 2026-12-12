// Package sqlite keeps secrets in the hub's database. No value is kept
// here: a secret's value is in the keyring.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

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

// Add implements secret.Repository.
func (r *Repository) Add(ctx context.Context, s secret.Secret) error {
	return r.inTx(ctx, "keep the secret "+s.ID, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			"INSERT INTO secrets (id, name, kind, provider, requests_per_minute, tokens_per_day) "+
				"VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING",
			s.ID, s.Name, s.Kind, s.Provider, s.Limits.RequestsPerMinute, s.Limits.TokensPerDay)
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
	s := secret.Secret{ID: id}
	err := r.db.QueryRowContext(ctx,
		"SELECT name, kind, provider, requests_per_minute, tokens_per_day FROM secrets WHERE id = ?", id).
		Scan(&s.Name, &s.Kind, &s.Provider, &s.Limits.RequestsPerMinute, &s.Limits.TokensPerDay)
	if errors.Is(err, sql.ErrNoRows) {
		return secret.Secret{}, secret.ErrNotFound
	}
	if err != nil {
		return secret.Secret{}, errorx.Wrap(err, "read the secret "+id)
	}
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
	rows, err := r.db.QueryContext(ctx, "SELECT id, name, kind, provider, requests_per_minute, tokens_per_day FROM secrets ORDER BY id")
	if err != nil {
		return nil, errorx.Wrap(err, "read the secrets")
	}
	list := []secret.Secret{}
	for rows.Next() {
		var s secret.Secret
		if err := rows.Scan(&s.ID, &s.Name, &s.Kind, &s.Provider, &s.Limits.RequestsPerMinute, &s.Limits.TokensPerDay); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read a secret"), rows.Close())
		}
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

// Change implements secret.Repository.
func (r *Repository) Change(ctx context.Context, s secret.Secret) error {
	return r.inTx(ctx, "change the secret "+s.ID, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE secrets SET name = ?, requests_per_minute = ?, tokens_per_day = ? WHERE id = ?",
			s.Name, s.Limits.RequestsPerMinute, s.Limits.TokensPerDay, s.ID)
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

// Remove implements secret.Repository. Its sites and variables go with
// it.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM secrets WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "remove the secret "+id)
	}
	return nil
}

// SetVariable implements secret.Repository.
func (r *Repository) SetVariable(ctx context.Context, id, bot, env string) error {
	var err error
	if env == "" {
		_, err = r.db.ExecContext(ctx, "DELETE FROM secret_variables WHERE secret = ? AND bot = ?", id, bot)
	} else {
		_, err = r.db.ExecContext(ctx,
			"INSERT INTO secret_variables (secret, bot, variable) VALUES (?, ?, ?) "+
				"ON CONFLICT (secret, bot) DO UPDATE SET variable = excluded.variable", id, bot, env)
	}
	if err != nil {
		return errorx.Wrap(err, "keep the variable of "+bot+" for the secret "+id)
	}
	return nil
}

// Variables implements secret.Repository.
func (r *Repository) Variables(ctx context.Context, id string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT bot, variable FROM secret_variables WHERE secret = ?", id)
	if err != nil {
		return nil, errorx.Wrap(err, "read the variables of the secret "+id)
	}
	variables := map[string]string{}
	for rows.Next() {
		var bot, variable string
		if err := rows.Scan(&bot, &variable); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read a variable"), rows.Close())
		}
		variables[bot] = variable
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, errorx.Wrap(err, "read the variables of the secret "+id)
	}
	return variables, nil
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
