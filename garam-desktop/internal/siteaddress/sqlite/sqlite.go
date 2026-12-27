// Package sqlite keeps the names and their addresses in the hub's
// database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/siteaddress"
	"github.com/garamsh/garam/lib/errorx"
)

// The states of an address, as site_addresses names them.
const (
	confirmed = "confirmed"
	found     = "found"
	barred    = "barred"
)

// begins are the tables that have a row once the names of a use there
// were at the first start have been taken.
var begins = map[siteaddress.Use]string{
	siteaddress.UseSites:  "site_addresses_begun",
	siteaddress.UseModels: "site_addresses_models_begun",
}

// Repository is the siteaddress.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ siteaddress.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Get implements siteaddress.Repository.
func (r *Repository) Get(ctx context.Context, host string) (siteaddress.Name, error) {
	names, err := r.read(ctx, "WHERE host = ?", host)
	if err != nil || len(names) == 0 {
		return siteaddress.Name{Host: host}, err
	}
	return names[0], nil
}

// List implements siteaddress.Repository.
func (r *Repository) List(ctx context.Context) ([]siteaddress.Name, error) {
	return r.read(ctx, "")
}

// read answers the names that where picks, in the order of their hosts.
func (r *Repository) read(ctx context.Context, where string, args ...any) (_ []siteaddress.Name, err error) {
	const what = "read the sites' addresses"
	rows, err := r.db.QueryContext(ctx,
		"SELECT host, address, state, host IN (SELECT host FROM site_addresses_taken) FROM site_addresses "+where+" ORDER BY host", args...)
	if err != nil {
		return nil, errorx.Wrap(err, what)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	names := []siteaddress.Name{}
	for rows.Next() {
		var (
			host, address, state string
			taken                bool
		)
		if err := rows.Scan(&host, &address, &state, &taken); err != nil {
			return nil, errorx.Wrap(err, what)
		}
		at, err := netip.ParseAddr(address)
		if err != nil {
			return nil, errorx.Wrap(err, what)
		}
		if len(names) == 0 || names[len(names)-1].Host != host {
			names = append(names, siteaddress.Name{Host: host, Taken: taken})
		}
		n := &names[len(names)-1]
		switch state {
		case confirmed:
			n.Confirmed = append(n.Confirmed, at)
		case found:
			n.Found = append(n.Found, at)
		case barred:
			n.Barred = append(n.Barred, at)
		}
	}
	for _, n := range names {
		for _, all := range [][]netip.Addr{n.Confirmed, n.Found, n.Barred} {
			slices.SortFunc(all, netip.Addr.Compare)
		}
	}
	return names, errorx.Wrap(rows.Err(), what)
}

// Keep implements siteaddress.Repository.
func (r *Repository) Keep(ctx context.Context, names ...siteaddress.Name) error {
	return r.inTx(ctx, func(tx *sql.Tx) error { return keep(ctx, tx, names) })
}

// Begun implements siteaddress.Repository.
func (r *Repository) Begun(ctx context.Context) ([]siteaddress.Use, error) {
	var begun []siteaddress.Use
	for use, table := range begins {
		var is bool
		if err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+")").Scan(&is); err != nil {
			return nil, errorx.Wrap(err, "read whether the sites' addresses were taken")
		}
		if is {
			begun = append(begun, use)
		}
	}
	return begun, nil
}

// Begin implements siteaddress.Repository.
func (r *Repository) Begin(ctx context.Context, names ...siteaddress.Name) error {
	return r.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range begins {
			if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+" (id) VALUES (1) ON CONFLICT DO NOTHING"); err != nil {
				return err
			}
		}
		return keep(ctx, tx, names)
	})
}

func keep(ctx context.Context, tx *sql.Tx, names []siteaddress.Name) error {
	for _, n := range names {
		for _, table := range []string{"site_addresses", "site_addresses_taken"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE host = ?", n.Host); err != nil {
				return err
			}
		}
		for state, all := range map[string][]netip.Addr{confirmed: n.Confirmed, found: n.Found, barred: n.Barred} {
			for _, at := range all {
				if _, err := tx.ExecContext(ctx, "INSERT INTO site_addresses (host, address, state) VALUES (?, ?, ?)",
					n.Host, at.String(), state); err != nil {
					return err
				}
			}
		}
		if !n.Taken {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO site_addresses_taken (host) VALUES (?)", n.Host); err != nil {
			return err
		}
	}
	return nil
}

// inTx runs do in a transaction, committed where it answers no error.
func (r *Repository) inTx(ctx context.Context, do func(*sql.Tx) error) error {
	const what = "keep the sites' addresses"
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return errorx.Wrap(err, what)
	}
	return errorx.Wrap(tx.Commit(), what)
}
