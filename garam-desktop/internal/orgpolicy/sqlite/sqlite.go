// Package sqlite keeps the organizations' decisions on this PC's bots in
// the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	"github.com/garamsh/garam/lib/errorx"
)

// Store is the orgpolicy.Store over the hub's database.
type Store struct {
	db *sql.DB
}

var _ orgpolicy.Store = (*Store)(nil)

// New returns the store over db, which store opened.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Get implements orgpolicy.Store.
func (s *Store) Get(ctx context.Context, account, org, bot string, checks []orgpolicy.Check) ([]orgpolicy.Entry, error) {
	entries := make([]orgpolicy.Entry, len(checks))
	for i, c := range checks {
		entries[i].Check = c
		var allow bool
		var at int64
		err := s.db.QueryRowContext(ctx,
			"SELECT allowed, fetched_at FROM organization_decisions "+
				"WHERE account = ? AND organization = ? AND bot = ? AND action = ? AND target = ?",
			account, org, bot, string(c.Action), c.Target).Scan(&allow, &at)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, errorx.Wrap(err, "read the organization's decision")
		}
		entries[i].Allow, entries[i].At = allow, time.Unix(0, at).UTC()
	}
	return entries, nil
}

// Put implements orgpolicy.Store.
func (s *Store) Put(ctx context.Context, account, org, bot string, answers []orgpolicy.Answer, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "keep the organization's decisions")
	}
	defer func() { _ = tx.Rollback() }()
	for _, a := range answers {
		_, err = tx.ExecContext(ctx,
			"INSERT INTO organization_decisions (account, organization, bot, action, target, allowed, fetched_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (account, organization, bot, action, target) "+
				"DO UPDATE SET allowed = excluded.allowed, fetched_at = excluded.fetched_at",
			account, org, bot, string(a.Action), a.Target, a.Allow, at.UnixNano())
		if err != nil {
			return errorx.Wrap(err, "keep the organization's decisions")
		}
	}
	if err := tx.Commit(); err != nil {
		return errorx.Wrap(err, "keep the organization's decisions")
	}
	return nil
}

// Account implements orgpolicy.Store.
func (s *Store) Account(ctx context.Context) (string, error) {
	var account string
	err := s.db.QueryRowContext(ctx,
		"SELECT account FROM organization_decisions ORDER BY fetched_at DESC LIMIT 1").Scan(&account)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", errorx.Wrap(err, "read whose decisions are kept")
	}
	return account, nil
}

// Forget implements orgpolicy.Store.
func (s *Store) Forget(ctx context.Context, org string) error {
	var err error
	if org == "" {
		_, err = s.db.ExecContext(ctx, "DELETE FROM organization_decisions")
	} else {
		_, err = s.db.ExecContext(ctx, "DELETE FROM organization_decisions WHERE organization = ?", org)
	}
	if err != nil {
		return errorx.Wrap(err, "forget the organization's decisions")
	}
	return nil
}
