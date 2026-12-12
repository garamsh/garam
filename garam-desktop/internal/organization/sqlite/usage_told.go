package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// UsageTold keeps, for each organization, the moment of the last stop
// of its bots that this PC told of.
type UsageTold struct {
	db *sql.DB
}

// NewUsageTold returns the UsageTold over db, which store opened.
func NewUsageTold(db *sql.DB) *UsageTold {
	return &UsageTold{db: db}
}

// Told answers the moment the organization was last told of, and false
// where it never was.
func (u *UsageTold) Told(ctx context.Context, organization string) (time.Time, bool, error) {
	var at int64
	err := u.db.QueryRowContext(ctx, "SELECT told_at FROM usage_told WHERE organization = ?", organization).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, errorx.Wrap(err, "read when the organization was told of a stop")
	}
	return time.Unix(0, at).UTC(), true, nil
}

// SetTold keeps at as the moment the organization was last told of.
func (u *UsageTold) SetTold(ctx context.Context, organization string, at time.Time) error {
	_, err := u.db.ExecContext(ctx,
		"INSERT INTO usage_told (organization, told_at) VALUES (?, ?) "+
			"ON CONFLICT (organization) DO UPDATE SET told_at = excluded.told_at",
		organization, at.UnixNano())
	if err != nil {
		return errorx.Wrap(err, "keep when the organization was told of a stop")
	}
	return nil
}
