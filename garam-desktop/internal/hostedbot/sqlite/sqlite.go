// Package sqlite keeps the hosted bots in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/hostedbot"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the hostedbot.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ hostedbot.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = "id, request, organization, name, soul, record, supervisor, COALESCE(bot, ''), state, enrollment, " +
	"expires_at, approved, enrollment_url, has_credential, isolation, removed, created_at"

// Add implements hostedbot.Repository.
func (r *Repository) Add(ctx context.Context, h hostedbot.Hosting) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO hosted_bots (id, request, organization, name, soul, record, state, created_at) "+
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		h.ID, h.Request, h.Organization, h.Name, h.SOUL, h.Record, string(h.State), h.CreatedAt.UnixNano())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return errorx.Wrap(hostedbot.ErrState, "this PC hosts that bot already")
		}
		return errorx.Wrap(err, "keep the hosted bot")
	}
	return nil
}

// Get implements hostedbot.Repository.
func (r *Repository) Get(ctx context.Context, id string) (hostedbot.Hosting, error) {
	h, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM hosted_bots WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return hostedbot.Hosting{}, hostedbot.ErrUnknown
	}
	if err != nil {
		return hostedbot.Hosting{}, errorx.Wrap(err, "read the hosted bot")
	}
	return h, nil
}

// List implements hostedbot.Repository.
func (r *Repository) List(ctx context.Context) (all []hostedbot.Hosting, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM hosted_bots ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the hosted bots")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the hosted bots")
		}
		all = append(all, h)
	}
	return all, rows.Err()
}

// ByBot implements hostedbot.Repository.
func (r *Repository) ByBot(ctx context.Context, bot string) (hostedbot.Hosting, bool, error) {
	h, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM hosted_bots WHERE bot = ?", bot))
	if errors.Is(err, sql.ErrNoRows) {
		return hostedbot.Hosting{}, false, nil
	}
	if err != nil {
		return hostedbot.Hosting{}, false, errorx.Wrap(err, "read the hosted bot")
	}
	return h, true, nil
}

// Save implements hostedbot.Repository.
func (r *Repository) Save(ctx context.Context, h hostedbot.Hosting) error {
	var bot, expires any
	if h.Bot != "" {
		bot = h.Bot
	}
	if !h.Expires.IsZero() {
		expires = h.Expires.UnixNano()
	}
	res, err := r.db.ExecContext(ctx, "UPDATE hosted_bots SET record = ?, supervisor = ?, bot = ?, state = ?, enrollment = ?, "+
		"expires_at = ?, approved = ?, enrollment_url = ?, has_credential = ?, isolation = ?, removed = ? WHERE id = ?",
		h.Record, h.Supervisor, bot, string(h.State), h.Enrollment, expires, h.Approved, h.EnrollmentURL, h.Credentialed,
		h.Isolation, h.Removed, h.ID)
	if err != nil {
		return errorx.Wrap(err, "keep the hosted bot")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return hostedbot.ErrUnknown
	}
	return nil
}

type scanner interface{ Scan(dest ...any) error }

func scan(row scanner) (hostedbot.Hosting, error) {
	var h hostedbot.Hosting
	var state string
	var expires sql.NullInt64
	var created int64
	err := row.Scan(&h.ID, &h.Request, &h.Organization, &h.Name, &h.SOUL, &h.Record, &h.Supervisor, &h.Bot, &state,
		&h.Enrollment, &expires, &h.Approved, &h.EnrollmentURL, &h.Credentialed, &h.Isolation, &h.Removed, &created)
	if err != nil {
		return hostedbot.Hosting{}, err
	}
	h.State, h.CreatedAt = hostedbot.State(state), time.Unix(0, created).UTC()
	if expires.Valid {
		h.Expires = time.Unix(0, expires.Int64).UTC()
	}
	return h, nil
}
