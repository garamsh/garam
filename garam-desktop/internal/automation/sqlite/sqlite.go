// Package sqlite reads the automations the hub kept in its database
// before they were files (ADR-0219 decision 17), which
// automation.ConvertLegacy moves into files once (ADR-0320).
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/lib/errorx"
)

// Legacy is the automation.Legacy over the hub's database.
type Legacy struct {
	db *sql.DB
}

var _ automation.Legacy = (*Legacy)(nil)

// New returns the reader over db, which store opened.
func New(db *sql.DB) *Legacy {
	return &Legacy{db: db}
}

// List implements automation.Legacy, in the order the rows were added.
func (l *Legacy) List(ctx context.Context) (all []automation.Resource, err error) {
	rows, err := l.db.QueryContext(ctx,
		"SELECT id, bot, schedule, text, enabled, since, last_fired_at FROM automations ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "read the automations of before")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var id, bot, schedule, text string
		var on bool
		var since int64
		var lastFired sql.NullInt64
		if err := rows.Scan(&id, &bot, &schedule, &text, &on, &since, &lastFired); err != nil {
			return nil, errorx.Wrap(err, "read the automations of before")
		}
		var s automation.Schedule
		if err := json.Unmarshal([]byte(schedule), &s); err != nil {
			return nil, errorx.Wrap(err, "read the schedule of "+id)
		}
		var last *time.Time
		if lastFired.Valid {
			at := time.Unix(0, lastFired.Int64).UTC()
			last = &at
		}
		all = append(all, automation.FromLegacy(id, bot, s, text, on, time.Unix(0, since).UTC(), last))
	}
	return all, rows.Err()
}
