// Package sqlite keeps connectors in the hub's database. No token is
// kept here: only the keyring reference that names one.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// Repository is the connectors.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ connectors.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Add implements connectors.Repository.
func (r *Repository) Add(ctx context.Context, c connectors.Connector) error {
	result, err := r.db.ExecContext(ctx,
		"INSERT INTO connectors (id, name, server_url, keyring_ref, provider, connected) VALUES (?, ?, ?, ?, ?, ?) "+
			"ON CONFLICT (id) DO NOTHING",
		c.ID, c.Name, c.ServerURL, c.KeyringRef, c.Provider, c.Connected)
	if err != nil {
		return fmt.Errorf("keep the connector %q: %w", c.ID, err)
	}
	added, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("keep the connector %q: %w", c.ID, err)
	}
	if added == 0 {
		return connectors.ErrTaken
	}
	return nil
}

// KeptFromWorkers implements connectors.Repository.
func (r *Repository) KeptFromWorkers(ctx context.Context, id string) ([]string, error) {
	return r.strings(ctx, "read who keeps the connector "+id+" from workers",
		"SELECT bot FROM bot_worker_items WHERE kind = 'connector' AND item = ? ORDER BY bot", id)
}

// ConnectionsKeptFromWorkers implements connectors.Repository.
func (r *Repository) ConnectionsKeptFromWorkers(ctx context.Context, bot string) ([]string, error) {
	return r.strings(ctx, "read the connections "+bot+" keeps from workers",
		"SELECT item FROM bot_worker_items WHERE kind = 'connection' AND bot = ? ORDER BY item", bot)
}

// SetForWorkers implements connectors.Repository.
func (r *Repository) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	return r.setForWorkers(ctx, "connector", id, bot, on)
}

// SetConnectionForWorkers implements connectors.Repository.
func (r *Repository) SetConnectionForWorkers(ctx context.Context, connection, bot string, on bool) error {
	return r.setForWorkers(ctx, "connection", connection, bot, on)
}

func (r *Repository) setForWorkers(ctx context.Context, kind, item, bot string, on bool) error {
	query := "INSERT INTO bot_worker_items (bot, kind, item) VALUES (?, ?, ?) ON CONFLICT DO NOTHING"
	if on {
		query = "DELETE FROM bot_worker_items WHERE bot = ? AND kind = ? AND item = ?"
	}
	if _, err := r.db.ExecContext(ctx, query, bot, kind, item); err != nil {
		return fmt.Errorf("keep whether workers may be given the %s %q: %w", kind, item, err)
	}
	return nil
}

func (r *Repository) strings(ctx context.Context, doing, query, arg string) (_ []string, err error) {
	rows, err := r.db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var all []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("%s: %w", doing, err)
		}
		all = append(all, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", doing, err)
	}
	return all, nil
}

// Connected implements connectors.Repository.
func (r *Repository) Connected(ctx context.Context, id, connected string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE connectors SET connected = ? WHERE id = ?", connected, id); err != nil {
		return fmt.Errorf("keep the connector %q connected: %w", id, err)
	}
	return nil
}

// Get implements connectors.Repository.
func (r *Repository) Get(ctx context.Context, id string) (connectors.Connector, error) {
	var c connectors.Connector
	err := r.db.QueryRowContext(ctx,
		"SELECT id, name, server_url, keyring_ref, provider, connected FROM connectors WHERE id = ?", id).
		Scan(&c.ID, &c.Name, &c.ServerURL, &c.KeyringRef, &c.Provider, &c.Connected)
	if errors.Is(err, sql.ErrNoRows) {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	if err != nil {
		return connectors.Connector{}, fmt.Errorf("read the connector %q: %w", id, err)
	}
	return c, nil
}

// List implements connectors.Repository.
func (r *Repository) List(ctx context.Context) (_ []connectors.Connector, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, name, server_url, keyring_ref, provider, connected FROM connectors ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("read the connectors: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	list := []connectors.Connector{}
	for rows.Next() {
		var c connectors.Connector
		if err := rows.Scan(&c.ID, &c.Name, &c.ServerURL, &c.KeyringRef, &c.Provider, &c.Connected); err != nil {
			return nil, fmt.Errorf("read a connector: %w", err)
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the connectors: %w", err)
	}
	return list, nil
}

// Remove implements connectors.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM connectors WHERE id = ?", id); err != nil {
		return fmt.Errorf("remove the connector %q: %w", id, err)
	}
	return nil
}
