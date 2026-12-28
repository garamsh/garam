package sqlite

import (
	"context"
	"database/sql"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// wroteFor is how long what will not be done stays to be seen, in
// milliseconds.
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
		if _, err := tx.ExecContext(ctx, "DELETE FROM remote_wrote WHERE folder = ? AND device = ? AND state <> 'waiting' AND at < ?", folder, to[:], w.At-wroteFor); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO remote_wrote (folder, device, word, bot, chat, card, pick, body, state, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			folder, to[:], word.ID[:], w.Bot, w.Chat, w.Card, w.Pick, w.Text, remote.WroteWaiting, w.At)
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
	return collect(ctx, r.db, "read what was said to another PC", func(scan func(...any) error) (remote.Wrote, error) {
		var w remote.Wrote
		var id []byte
		err := scan(&id, &w.Bot, &w.Chat, &w.Card, &w.Pick, &w.Text, &w.State, &w.Reason, &w.At)
		copy(w.ID[:], id)
		return w, err
	}, "SELECT word, bot, chat, card, pick, body, state, reason, at FROM remote_wrote WHERE folder = ? AND device = ? ORDER BY at, rowid", folder, to[:])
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
