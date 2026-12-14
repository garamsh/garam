// Package sqlite keeps what this PC's mvmd came to for garam in the
// hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the mvmd.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ mvmd.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Get implements mvmd.Repository.
func (r *Repository) Get(ctx context.Context) (mvmd.Host, error) {
	var (
		host              mvmd.Host
		missing           string
		notAfter, setUpAt int64
	)
	err := r.db.QueryRowContext(ctx,
		"SELECT state, machine_api, certificate, key_file, ca, proxy, proxy_ca, gateway_key, not_after, missing, error, set_up_at FROM mvmd_host WHERE id = 1").
		Scan(&host.State, &host.MachineAPI, &host.Certificate, &host.Key, &host.CA, &host.Proxy, &host.ProxyCA, &host.GatewayKey, &notAfter,
			&missing, &host.Error, &setUpAt)
	if errors.Is(err, sql.ErrNoRows) {
		return mvmd.Host{State: mvmd.StateUnasked}, nil
	}
	if err != nil {
		return mvmd.Host{}, errorx.Wrap(err, "read this PC's mvmd")
	}
	if err := json.Unmarshal([]byte(missing), &host.Missing); err != nil {
		return mvmd.Host{}, errorx.Wrap(err, "read the conditions this PC's mvmd misses")
	}
	host.NotAfter, host.At = moment(notAfter), moment(setUpAt)
	return host, nil
}

// Put implements mvmd.Repository.
func (r *Repository) Put(ctx context.Context, host mvmd.Host) error {
	missing, err := json.Marshal(host.Missing)
	if err != nil {
		return errorx.Wrap(err, "write the conditions this PC's mvmd misses")
	}
	_, err = r.db.ExecContext(ctx,
		"INSERT INTO mvmd_host (id, state, machine_api, certificate, key_file, ca, proxy, proxy_ca, gateway_key, not_after, missing, error, set_up_at) "+
			"VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET state = excluded.state, "+
			"machine_api = excluded.machine_api, certificate = excluded.certificate, key_file = excluded.key_file, "+
			"ca = excluded.ca, proxy = excluded.proxy, proxy_ca = excluded.proxy_ca, gateway_key = excluded.gateway_key, not_after = excluded.not_after, missing = excluded.missing, error = excluded.error, "+
			"set_up_at = excluded.set_up_at",
		host.State, host.MachineAPI, host.Certificate, host.Key, host.CA, host.Proxy, host.ProxyCA, host.GatewayKey, milli(host.NotAfter), string(missing),
		host.Error, milli(host.At))
	if err != nil {
		return errorx.Wrap(err, "keep this PC's mvmd")
	}
	return nil
}

// milli is t in Unix milliseconds, 0 for the zero time.
func milli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// moment is the time of Unix milliseconds ms, the zero time for 0.
func moment(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
