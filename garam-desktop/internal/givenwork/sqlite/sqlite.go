// Package sqlite keeps whose work starts a bot in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the givenwork.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ givenwork.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// Of implements givenwork.Repository.
func (r *Repository) Of(ctx context.Context, bot string) (givenwork.Kept, error) {
	var kept givenwork.Kept
	var chosen string
	err := r.db.QueryRowContext(ctx, "SELECT started, everybody, chosen, basis, told FROM given_work WHERE bot = ?", bot).
		Scan(&kept.On, &kept.Everybody, &chosen, &kept.Basis, &kept.Told)
	if errors.Is(err, sql.ErrNoRows) {
		return givenwork.Kept{}, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(chosen), &kept.Chosen)
	}
	if err != nil {
		return givenwork.Kept{}, errorx.Wrap(err, "read whose work starts the bot", errorx.KindInternal)
	}
	return kept, nil
}

// Save implements givenwork.Repository.
func (r *Repository) Save(ctx context.Context, bot string, k givenwork.Kept) error {
	chosen, err := json.Marshal(k.Chosen)
	if err == nil {
		_, err = r.db.ExecContext(ctx, "INSERT INTO given_work (bot, started, everybody, chosen, basis, told) VALUES (?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT (bot) DO UPDATE SET started = excluded.started, everybody = excluded.everybody, "+
			"chosen = excluded.chosen, basis = excluded.basis, told = excluded.told",
			bot, k.On, k.Everybody, string(chosen), k.Basis, k.Told)
	}
	return errorx.Wrap(err, "keep whose work starts the bot", errorx.KindInternal)
}

// KeepCall implements givenwork.Repository.
func (r *Repository) KeepCall(ctx context.Context, bot, call, turn string) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO given_calls (bot, call, turn) VALUES (?, ?, ?) ON CONFLICT (bot, call) DO NOTHING", bot, call, turn)
	if err != nil {
		return errorx.Wrap(err, "keep which turn asked for a call", errorx.KindInternal)
	}
	return nil
}

// CallTurn implements givenwork.Repository.
func (r *Repository) CallTurn(ctx context.Context, bot, call string) (string, error) {
	var turn string
	err := r.db.QueryRowContext(ctx, "SELECT turn FROM given_calls WHERE bot = ? AND call = ?", bot, call).Scan(&turn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", errorx.Wrap(err, "read which turn asked for a call", errorx.KindInternal)
	}
	return turn, nil
}

// Forget implements givenwork.Repository.
func (r *Repository) Forget(ctx context.Context, bot string) error {
	for _, drop := range []string{"DELETE FROM given_work WHERE bot = ?", "DELETE FROM given_calls WHERE bot = ?"} {
		if _, err := r.db.ExecContext(ctx, drop, bot); err != nil {
			return errorx.Wrap(err, "forget what started the bot", errorx.KindInternal)
		}
	}
	return nil
}
