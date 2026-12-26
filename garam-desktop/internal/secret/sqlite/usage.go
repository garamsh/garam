package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

var _ secret.UsageStore = (*Repository)(nil)

// CountUsed implements secret.UsageStore.
func (r *Repository) CountUsed(ctx context.Context, epoch string, through int64, used []secret.DayTokens) error {
	return r.inTx(ctx, "keep what the bots used of their model keys", func(tx *sql.Tx) error {
		newest := ""
		for _, u := range used {
			if _, err := tx.ExecContext(ctx, "INSERT INTO model_key_tokens (binding, day, tokens) VALUES (?, ?, ?) "+
				"ON CONFLICT (binding, day) DO UPDATE SET tokens = tokens + excluded.tokens", u.Binding, u.Day, u.Tokens); err != nil {
				return err
			}
			newest = max(newest, u.Day)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM model_key_tokens WHERE day < ?", newest); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO model_key_counted (epoch, through) VALUES (?, ?) "+
			"ON CONFLICT (epoch) DO UPDATE SET through = excluded.through", epoch, through)
		return err
	})
}

// Counted implements secret.UsageStore.
func (r *Repository) Counted(ctx context.Context, epoch string) (int64, error) {
	var through int64
	err := r.db.QueryRowContext(ctx, "SELECT through FROM model_key_counted WHERE epoch = ?", epoch).Scan(&through)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return through, errorx.Wrap(err, "read how far a gateway's records are counted")
}

// Forgotten implements secret.UsageStore.
func (r *Repository) Forgotten(ctx context.Context, epoch string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM model_key_counted WHERE epoch = ?", epoch)
	return errorx.Wrap(err, "forget how far a gateway's records are counted")
}

// UsedOn implements secret.UsageStore.
func (r *Repository) UsedOn(ctx context.Context, day string) (_ map[string]int64, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT binding, tokens FROM model_key_tokens WHERE day = ?", day)
	if err != nil {
		return nil, errorx.Wrap(err, "read what the bots used of their model keys")
	}
	used := map[string]int64{}
	for rows.Next() {
		var binding string
		var tokens int64
		if err := rows.Scan(&binding, &tokens); err != nil {
			return nil, errors.Join(errorx.Wrap(err, "read what a bot used of a model key"), rows.Close())
		}
		used[binding] = tokens
	}
	return used, errorx.Wrap(errors.Join(rows.Err(), rows.Close()), "read what the bots used of their model keys")
}
