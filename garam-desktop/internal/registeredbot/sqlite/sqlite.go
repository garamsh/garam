// Package sqlite keeps the registered bots in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the registeredbot.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ registeredbot.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// The column removed holds Disconnected: an earlier release deleted the
// bot in the clean-up it records.
const columns = "id, organization, slug, name, soul, soul_version, state, COALESCE(bot, ''), isolation, ai_engine, ai_company, ai_model, ai_told_at, workspace_kind, removed, halted, created_at, ended_at, seat, personal, paused, withheld, bot_gone, held, aside, look"

// Add implements registeredbot.Repository.
func (r *Repository) Add(ctx context.Context, g registeredbot.Registration) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO registered_bots "+
		"(id, organization, slug, name, soul, soul_version, state, isolation, workspace_kind, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		g.ID, g.Organization, g.Slug, g.Name, g.SOUL, g.SoulVersion, string(g.State), g.Isolation, g.WorkspaceKind, g.CreatedAt.UnixNano())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return errorx.Wrap(registeredbot.ErrState, "this PC keeps that registration already")
		}
		return errorx.Wrap(err, "keep the registration")
	}
	return nil
}

// Get implements registeredbot.Repository.
func (r *Repository) Get(ctx context.Context, id string) (registeredbot.Registration, error) {
	g, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM registered_bots WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return registeredbot.Registration{}, registeredbot.ErrUnknown
	}
	if err != nil {
		return registeredbot.Registration{}, errorx.Wrap(err, "read the registration")
	}
	return g, nil
}

// List implements registeredbot.Repository.
func (r *Repository) List(ctx context.Context) (all []registeredbot.Registration, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM registered_bots ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the registrations")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		g, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the registrations")
		}
		all = append(all, g)
	}
	return all, rows.Err()
}

// ByBot implements registeredbot.Repository.
func (r *Repository) ByBot(ctx context.Context, bot string) (registeredbot.Registration, bool, error) {
	g, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM registered_bots WHERE bot = ?", bot))
	if errors.Is(err, sql.ErrNoRows) {
		return registeredbot.Registration{}, false, nil
	}
	if err != nil {
		return registeredbot.Registration{}, false, errorx.Wrap(err, "read the registration")
	}
	return g, true, nil
}

// Save implements registeredbot.Repository.
func (r *Repository) Save(ctx context.Context, g registeredbot.Registration) error {
	var bot, ended, told any
	if g.Bot != "" {
		bot = g.Bot
	}
	if !g.EndedAt.IsZero() {
		ended = g.EndedAt.UnixNano()
	}
	if !g.AIToldAt.IsZero() {
		told = g.AIToldAt.UnixNano()
	}
	if g.Withheld == nil {
		g.Withheld = []registeredbot.Given{}
	}
	withheld, err := json.Marshal(g.Withheld)
	if err != nil {
		return errorx.Wrap(err, "keep the registration")
	}
	var look []byte
	if g.Look != (participant.Drawn{}) {
		if look, err = json.Marshal(g.Look); err != nil {
			return errorx.Wrap(err, "keep the registration")
		}
	}
	res, err := r.db.ExecContext(ctx, "UPDATE registered_bots SET name = ?, soul = ?, soul_version = ?, state = ?, "+
		"bot = ?, isolation = ?, ai_engine = ?, ai_company = ?, ai_model = ?, ai_told_at = ?, workspace_kind = ?, removed = ?, halted = ?, ended_at = ?, seat = ?, personal = ?, paused = ?, withheld = ?, bot_gone = ?, aside = ?, look = ? WHERE id = ?",
		g.Name, g.SOUL, g.SoulVersion, string(g.State), bot, g.Isolation,
		g.AI.Engine, g.AI.Company, g.AI.Model, told, g.WorkspaceKind, g.Disconnected, g.Halted, ended, g.Seat, g.Personal, string(g.Paused), string(withheld), g.Gone, g.Aside, string(look), g.ID)
	if err != nil {
		return errorx.Wrap(err, "keep the registration")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return registeredbot.ErrUnknown
	}
	return nil
}

// Unhold implements registeredbot.Repository.
func (r *Repository) Unhold(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE registered_bots SET held = 0 WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "keep the registration")
	}
	return nil
}

// Delivered implements registeredbot.Repository.
func (r *Repository) Delivered(ctx context.Context, registration, remote string) (bool, error) {
	return r.exists(ctx, registration, remote, "in")
}

// ReplyTold implements registeredbot.Repository.
func (r *Repository) ReplyTold(ctx context.Context, registration, remote string) (bool, error) {
	return r.exists(ctx, registration, remote, "out")
}

func (r *Repository) exists(ctx context.Context, registration, remote, direction string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM registered_bot_mail WHERE registration = ? AND remote = ? AND direction = ?",
		registration, remote, direction).Scan(&n)
	if err != nil {
		return false, errorx.Wrap(err, "read the organization's mail")
	}
	return n > 0, nil
}

// AddMail implements registeredbot.Repository.
func (r *Repository) AddMail(ctx context.Context, registration, message, remote string, in bool) error {
	direction := "out"
	if in {
		direction = "in"
	}
	_, err := r.db.ExecContext(ctx, "INSERT INTO registered_bot_mail (message, registration, remote, direction) VALUES (?, ?, ?, ?)",
		message, registration, remote, direction)
	if err != nil {
		return errorx.Wrap(err, "keep the organization's mail")
	}
	return nil
}

// Remote implements registeredbot.Repository.
func (r *Repository) Remote(ctx context.Context, registration, message string) (string, bool, error) {
	var remote string
	err := r.db.QueryRowContext(ctx, "SELECT remote FROM registered_bot_mail WHERE registration = ? AND message = ? AND direction = 'in'",
		registration, message).Scan(&remote)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, errorx.Wrap(err, "read the organization's mail")
	}
	return remote, true, nil
}

// Choose implements registeredbot.Repository.
func (r *Repository) Choose(ctx context.Context, k registeredbot.Kept) error {
	_, err := r.db.ExecContext(ctx, "INSERT OR REPLACE INTO seat_choices "+
		"(organization, seat, request, version, engine, model, account, workspace_kind, personal, bot_key) "+
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		k.Organization, k.Seat, k.Request, k.Version, k.Engine, k.Model, k.Account, k.WorkspaceKind, k.Personal, k.Key)
	if err != nil {
		return errorx.Wrap(err, "keep the choice for the seat")
	}
	return nil
}

// Choice implements registeredbot.Repository.
func (r *Repository) Choice(ctx context.Context, org, seat string) (registeredbot.Kept, bool, error) {
	k := registeredbot.Kept{Organization: org, Seat: seat}
	err := r.db.QueryRowContext(ctx, "SELECT request, version, engine, model, account, workspace_kind, personal, bot_key "+
		"FROM seat_choices WHERE organization = ? AND seat = ?", org, seat).
		Scan(&k.Request, &k.Version, &k.Engine, &k.Model, &k.Account, &k.WorkspaceKind, &k.Personal, &k.Key)
	if errors.Is(err, sql.ErrNoRows) {
		return registeredbot.Kept{}, false, nil
	}
	if err != nil {
		return registeredbot.Kept{}, false, errorx.Wrap(err, "read the choice for the seat")
	}
	return k, true, nil
}

// Forget implements registeredbot.Repository.
func (r *Repository) Forget(ctx context.Context, org, seat string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM seat_choices WHERE organization = ? AND seat = ?", org, seat); err != nil {
		return errorx.Wrap(err, "drop the choice for the seat")
	}
	return nil
}

// Drop implements registeredbot.Repository.
func (r *Repository) Drop(ctx context.Context, id string) (err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "drop the registration")
	}
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		"DELETE FROM registered_bot_mail WHERE registration = ?",
		"DELETE FROM registered_bot_moved_memory WHERE registration = ?",
		"DELETE FROM registered_bots WHERE id = ?",
	} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return errorx.Wrap(err, "drop the registration")
		}
	}
	return errorx.Wrap(tx.Commit(), "drop the registration")
}

// DropChoices implements registeredbot.Repository.
func (r *Repository) DropChoices(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM seat_choices"); err != nil {
		return errorx.Wrap(err, "drop the choices for the seats")
	}
	return nil
}

type scanner interface{ Scan(dest ...any) error }

func scan(s scanner) (registeredbot.Registration, error) {
	var (
		g       registeredbot.Registration
		state   string
		created int64
		ended   sql.NullInt64
		told    sql.NullInt64
		removed int
		halted  int
		held    string
		look    string
	)
	if err := s.Scan(&g.ID, &g.Organization, &g.Slug, &g.Name, &g.SOUL, &g.SoulVersion, &state,
		&g.Bot, &g.Isolation, &g.AI.Engine, &g.AI.Company, &g.AI.Model, &told, &g.WorkspaceKind, &removed, &halted, &created, &ended, &g.Seat, &g.Personal, &g.Paused, &held, &g.Gone, &g.Held, &g.Aside, &look); err != nil {
		return registeredbot.Registration{}, err
	}
	if err := json.Unmarshal([]byte(held), &g.Withheld); err != nil {
		return registeredbot.Registration{}, err
	}
	if look != "" {
		if err := json.Unmarshal([]byte(look), &g.Look); err != nil {
			return registeredbot.Registration{}, err
		}
	}
	g.State, g.Disconnected, g.Halted = registeredbot.State(state), removed != 0, halted != 0
	g.CreatedAt = time.Unix(0, created).UTC()
	if told.Valid {
		g.AIToldAt = time.Unix(0, told.Int64).UTC()
	}
	if ended.Valid {
		g.EndedAt = time.Unix(0, ended.Int64).UTC()
	}
	return g, nil
}

// MovedMemory implements registeredbot.Repository.
func (r *Repository) MovedMemory(ctx context.Context, registration string) (map[string]int, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT page, version FROM registered_bot_moved_memory WHERE registration = ?", registration)
	if err != nil {
		return nil, errorx.Wrap(err, "read the memory brought over")
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var page string
		var version int
		if err := rows.Scan(&page, &version); err != nil {
			return nil, errorx.Wrap(err, "read the memory brought over")
		}
		out[page] = version
	}
	return out, errorx.Wrap(rows.Err(), "read the memory brought over")
}

// KeepMoved implements registeredbot.Repository.
func (r *Repository) KeepMoved(ctx context.Context, registration string, m registeredbot.MovedPage) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO registered_bot_moved_memory (registration, page, version) VALUES (?, ?, ?) "+
			"ON CONFLICT (registration, page) DO UPDATE SET version = excluded.version",
		registration, m.ID, m.Version)
	return errorx.Wrap(err, "keep the memory brought over")
}
