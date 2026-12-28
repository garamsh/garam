package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// wroteFor is how long what will not be done stays to be seen, and what a
// receipt answered is kept, in milliseconds.
const wroteFor = 8 * 24 * 60 * 60 * 1000

// Write implements remote.Repository.
func (r *Repository) Write(ctx context.Context, folder string, to format.Hash, word remote.Queued, w remote.Wrote) error {
	return r.within(ctx, "keep what was said to another PC", func(tx *sql.Tx) error {
		if err := peer(ctx, tx, folder, to); err != nil {
			return err
		}
		if err := queue(ctx, tx, folder, to, word); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO remote_wrote (folder, device, word, pc, bot, chat, card, pick, body, state, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			folder, to[:], word.ID[:], w.PC, w.Bot, w.Chat, w.Card, w.Pick, w.Text, remote.WroteWaiting, w.At)
		return err
	})
}

// WriteTakeBack implements remote.Repository.
func (r *Repository) WriteTakeBack(ctx context.Context, folder string, to format.Hash, word remote.Queued, of format.RandomID) error {
	return r.within(ctx, "keep the taking back of a word", func(tx *sql.Tx) error {
		if err := peer(ctx, tx, folder, to); err != nil {
			return err
		}
		if err := queue(ctx, tx, folder, to, word); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET taking = ? WHERE folder = ? AND device = ? AND word = ?", word.ID[:], folder, to[:], of[:])
		return err
	})
}

// Wrote implements remote.Repository.
func (r *Repository) Wrote(ctx context.Context, folder string, to format.Hash) ([]remote.Wrote, error) {
	return r.wrote(ctx, "folder = ? AND device = ?", folder, to[:])
}

// Lost implements remote.Repository.
func (r *Repository) Lost(ctx context.Context, folder string) ([]remote.Wrote, error) {
	return r.wrote(ctx, "folder = ? AND card = '' AND state IN ('undelivered', 'refused')", folder)
}

func (r *Repository) wrote(ctx context.Context, where string, args ...any) ([]remote.Wrote, error) {
	return collect(ctx, r.db, "read what was said to another PC", func(scan func(...any) error) (remote.Wrote, error) {
		var w remote.Wrote
		var id, host []byte
		err := scan(&id, &host, &w.PC, &w.Bot, &w.Chat, &w.Card, &w.Pick, &w.Text, &w.State, &w.Reason, &w.At)
		copy(w.ID[:], id)
		copy(w.Host[:], host)
		return w, err
	}, "SELECT word, device, pc, bot, chat, card, pick, body, state, reason, at FROM remote_wrote WHERE "+where+" ORDER BY at, rowid", args...)
}

// ForgetLost implements remote.Repository.
func (r *Repository) ForgetLost(ctx context.Context, folder string, word format.RandomID) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_wrote WHERE folder = ? AND word = ? AND state IN ('undelivered', 'refused')", folder, word[:])
	return errorx.Wrap(err, "forget what was not delivered")
}

// Unsendable implements remote.Repository.
func (r *Repository) Unsendable(ctx context.Context, folder string, to format.Hash, word format.RandomID) error {
	return r.within(ctx, "drop a word that cannot be sent", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_outbox WHERE folder = ? AND device = ? AND word = ?", folder, to[:], word[:]); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET state = 'undelivered' WHERE folder = ? AND device = ? AND word = ?", folder, to[:], word[:])
		return err
	})
}

// Age implements remote.Repository.
func (r *Repository) Age(ctx context.Context, now int64, waiting time.Duration) error {
	ended := now - waiting.Milliseconds()
	return r.within(ctx, "age what was said to other PCs", func(tx *sql.Tx) error {
		// The word and the taking back of it end together.
		for _, column := range []string{"word", "taking"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM remote_outbox WHERE (folder, device, word) IN "+
				"(SELECT folder, device, "+column+" FROM remote_wrote WHERE state = 'waiting' AND at < ?)", ended); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET state = 'undelivered' WHERE state = 'waiting' AND at < ?", ended); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM remote_wrote WHERE state = 'undelivered' AND at < ? OR state NOT IN ('waiting', 'undelivered') AND at < ?",
			ended-wroteFor, now-wroteFor)
		return err
	})
}

// Shown implements remote.Repository.
func (r *Repository) Shown(ctx context.Context, folder string, to format.Hash, words []format.RandomID) error {
	return r.within(ctx, "forget what the other PC shows", func(tx *sql.Tx) error {
		for _, id := range words {
			if _, err := tx.ExecContext(ctx, "DELETE FROM remote_wrote WHERE folder = ? AND device = ? AND word = ?", folder, to[:], id[:]); err != nil {
				return err
			}
		}
		return nil
	})
}

// Undelivered implements remote.Repository.
func (r *Repository) Undelivered(ctx context.Context, folder string, to format.Hash, words []format.RandomID) error {
	return errorx.Wrap(r.within(ctx, "set apart what will not be done", func(tx *sql.Tx) error {
		for _, id := range words {
			if _, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET state = ?, bot = '' WHERE folder = ? AND device = ? AND word = ?", remote.WroteUndelivered, folder, to[:], id[:]); err != nil {
				return err
			}
		}
		return nil
	}), "set apart what will not be done")
}

// answered keeps what a receipt says of a word of this PC's.
func answered(ctx context.Context, tx *sql.Tx, folder string, from format.Hash, a remote.Answered) error {
	// The receipt of a taking back names the word it took.
	if a.Outcome == format.OutcomeTakenBack {
		if _, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET state = ? WHERE folder = ? AND device = ? AND taking = ?",
			remote.WroteTakenBack, folder, from[:], a.Word[:]); err != nil {
			return err
		}
	}
	state := map[string]remote.WroteState{
		format.OutcomeReceived: remote.WroteReceived, format.OutcomeTakenBack: remote.WroteTakenBack, format.OutcomeRefused: remote.WroteRefused,
	}[a.Outcome]
	if state == "" {
		return nil
	}
	// The card as it stands says what became of an answer that was taken.
	if state == remote.WroteReceived {
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_wrote WHERE folder = ? AND device = ? AND word = ? AND card <> ''", folder, from[:], a.Word[:]); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE remote_wrote SET state = ?, reason = ? WHERE folder = ? AND device = ? AND word = ?",
		state, a.Reason, folder, from[:], a.Word[:])
	return err
}
