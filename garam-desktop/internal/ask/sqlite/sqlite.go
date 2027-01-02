// Package sqlite keeps the cards in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/ask"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the ask.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ ask.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = "id, bot, task, kind, message, choices, facts, effect, revision, state, answer, ref_kind, ref, told, asked_at, gone, unsent, device, press, context, multiple"

func (r *Repository) write(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Add implements ask.Repository.
func (r *Repository) Add(ctx context.Context, row ask.Row, withdraw bool) error {
	choices, err := json.Marshal(row.Choices)
	if err != nil {
		return errorx.Wrap(err, "keep the card")
	}
	facts, err := json.Marshal(row.Facts)
	if err != nil {
		return errorx.Wrap(err, "keep the card")
	}
	err = r.write(ctx, func(tx *sql.Tx) error {
		// A card is in the chat of the turn that asked, and else in the
		// bot's first chat. A chat has one open question.
		var chat string
		if err := tx.QueryRowContext(ctx,
			"SELECT COALESCE((SELECT c.id FROM messages m JOIN chats c ON c.id = m.chat WHERE m.id = ?1 AND c.bot = ?2), ?2)",
			row.Task, row.Bot).Scan(&chat); err != nil {
			return err
		}
		if withdraw {
			if _, err := tx.ExecContext(ctx,
				"UPDATE cards SET state = ? WHERE chat = ? AND state = ? AND kind NOT IN (?, ?)",
				card.StateWithdrawn, chat, card.StateOpen, card.KindSend, card.KindCall); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO cards ("+columns+", chat) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, 0, ?, 0, 0, '', '', ?, ?, ?)",
			row.ID, row.Bot, row.Task, row.Kind, row.Message, string(choices), string(facts), row.Effect,
			row.Revision, row.State, row.RefKind, row.Ref, row.AskedAt.UnixMilli(), row.Context, row.Multiple, chat)
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "keep the card")
	}
	return nil
}

func scan(row interface{ Scan(...any) error }) (ask.Row, error) {
	var r ask.Row
	var choices, facts, answer string
	var askedAt, endedAt int64
	if err := row.Scan(&r.ID, &r.Bot, &r.Task, &r.Kind, &r.Message, &choices, &facts, &r.Effect,
		&r.Revision, &r.State, &answer, &r.RefKind, &r.Ref, &r.Told, &askedAt, &r.Gone, &r.Unsent, &r.Device, &r.Press,
		&r.Context, &r.Multiple, &endedAt, &r.Chat); err != nil {
		return ask.Row{}, err
	}
	r.AskedAt = time.UnixMilli(askedAt).UTC()
	if endedAt != 0 {
		ended := time.UnixMilli(endedAt).UTC()
		r.EndedAt = &ended
	}
	if err := errors.Join(json.Unmarshal([]byte(choices), &r.Choices), json.Unmarshal([]byte(facts), &r.Facts)); err != nil {
		return ask.Row{}, err
	}
	if answer != "" {
		if err := json.Unmarshal([]byte(answer), &r.Answer); err != nil {
			return ask.Row{}, err
		}
	}
	return r, nil
}

// Get implements ask.Repository.
func (r *Repository) Get(ctx context.Context, id string) (ask.Row, error) {
	row, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+", ended_at, chat FROM cards WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return ask.Row{}, ask.ErrUnknown
	}
	if err != nil {
		return ask.Row{}, errorx.Wrap(err, "read the card")
	}
	return row, nil
}

func (r *Repository) list(ctx context.Context, where string, args ...any) (all []ask.Row, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+columns+", ended_at, chat FROM cards WHERE "+where+" ORDER BY asked_at, rowid", args...)
	if err != nil {
		return nil, errorx.Wrap(err, "list the cards")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the cards")
		}
		all = append(all, row)
	}
	return all, rows.Err()
}

// Open implements ask.Repository.
func (r *Repository) Open(ctx context.Context) ([]ask.Row, error) {
	return r.list(ctx, "state = ? AND deferred = 0", card.StateOpen)
}

// Of implements ask.Repository.
func (r *Repository) Of(ctx context.Context, bot string) ([]ask.Row, error) {
	return r.list(ctx, "bot = ? AND deferred = 0", bot)
}

// Change implements ask.Repository.
func (r *Repository) Change(ctx context.Context, row ask.Row) error {
	choices, errChoices := json.Marshal(row.Choices)
	facts, errFacts := json.Marshal(row.Facts)
	err := errors.Join(errChoices, errFacts)
	if err == nil {
		_, err = r.db.ExecContext(ctx, "UPDATE cards SET choices = ?, facts = ?, effect = ?, revision = ? WHERE id = ? AND state = ?",
			string(choices), string(facts), string(row.Effect), row.Revision, row.ID, card.StateOpen)
	}
	if err != nil {
		return errorx.Wrap(err, "keep the card's facts")
	}
	return nil
}

// Withdraw implements ask.Repository.
func (r *Repository) Withdraw(ctx context.Context, id string, at time.Time) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE cards SET state = ?, gone = 1, ended_at = ? WHERE id = ? AND state = ?",
		card.StateWithdrawn, at.UnixMilli(), id, card.StateOpen); err != nil {
		return errorx.Wrap(err, "withdraw the card")
	}
	return nil
}

// Delete implements ask.Repository.
func (r *Repository) Delete(ctx context.Context, bot string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM cards WHERE bot = ? AND deferred = 0", bot); err != nil {
		return errorx.Wrap(err, "delete the cards")
	}
	return nil
}

// DeleteChat implements ask.Repository. The bound is by the PC's clock:
// cards have no number that only grows.
func (r *Repository) DeleteChat(ctx context.Context, chat string, until time.Time) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM cards WHERE chat = ? AND deferred = 0 AND asked_at <= ?",
		chat, until.UnixMilli()); err != nil {
		return errorx.Wrap(err, "delete the chat's cards")
	}
	return nil
}

// Defer implements ask.Repository.
func (r *Repository) Defer(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "UPDATE cards SET state = ?, deferred = 1 WHERE id = ?",
		card.StateWithdrawn, id); err != nil {
		return errorx.Wrap(err, "keep the card to refuse")
	}
	return nil
}

// Deferred implements ask.Repository.
func (r *Repository) Deferred(ctx context.Context) ([]ask.Row, error) {
	return r.list(ctx, "deferred = 1")
}

// Drop implements ask.Repository.
func (r *Repository) Drop(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM cards WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "drop the card")
	}
	return nil
}

// Purge implements ask.Repository.
func (r *Repository) Purge(ctx context.Context, before time.Time) error {
	// A card ended when it was withdrawn or answered.
	const ended = "kind = ? AND state <> 'open' AND " +
		"COALESCE(NULLIF(ended_at, 0), NULLIF(answered_at, 0), asked_at) < ?"
	err := r.write(ctx, func(tx *sql.Tx) error {
		// What the service answered is in the message that told the bot,
		// and in a copy of it sent again.
		if _, err := tx.ExecContext(ctx,
			"UPDATE messages SET card_note = '' WHERE card_note <> '' AND card_note IN "+
				"(SELECT card_note FROM messages WHERE id IN (SELECT told_in FROM cards WHERE "+ended+"))",
			card.KindCall, before.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			// Where the call stood, and any doubt of it, stay: its card still says whether it
			// is known to have been done.
			"UPDATE cards SET effect = '{}', told = 1, facts = (SELECT json_group_array(json(value)) "+
				"FROM json_each(cards.facts) WHERE json_extract(value, '$.Name') IN ('state', 'doubt')) "+
				"WHERE effect <> '{}' AND "+ended,
			card.KindCall, before.UnixMilli())
		return err
	})
	if err != nil {
		return errorx.Wrap(err, "delete the old calls")
	}
	return nil
}

// Told implements ask.Repository.
func (r *Repository) Told(ctx context.Context, ids []string, message string) error {
	err := r.write(ctx, func(tx *sql.Tx) error { return told(ctx, tx, ids, message) })
	if err != nil {
		return errorx.Wrap(err, "record what the bot was told")
	}
	return nil
}

func told(ctx context.Context, tx *sql.Tx, ids []string, message string) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "UPDATE cards SET told = 1, told_in = ? WHERE id = ?", message, id); err != nil {
			return err
		}
	}
	return nil
}

// errClosed rolls back the writes of an answer to a card that is not
// open.
var errClosed = errors.New("the card is not open")

// Commit implements ask.Repository.
func (r *Repository) Commit(ctx context.Context, w ask.Writes) (bool, error) {
	answer, err := json.Marshal(w.Answer)
	if err != nil {
		return false, errorx.Wrap(err, "keep the answer")
	}
	err = r.write(ctx, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx,
			"UPDATE cards SET state = ?, answer = ?, answered_at = ?, device = ?, press = ? WHERE id = ? AND state = ?",
			card.StateAnswered, string(answer), w.Answer.At.UnixMilli(), w.Device, w.Press, w.Card, card.StateOpen)
		if err != nil {
			return err
		}
		if n, err := done.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, errClosed)
		}
		return apply(ctx, tx, w)
	})
	if errors.Is(err, errClosed) {
		return false, nil
	}
	if err != nil {
		return false, errorx.Wrap(err, "keep the answer")
	}
	return true, nil
}

// apply makes the changes of w besides the card's answer.
func apply(ctx context.Context, tx *sql.Tx, w ask.Writes) error {
	exec := func(query string, args ...any) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	}
	if g := w.Grant; g != nil {
		if err := exec("INSERT INTO grants (principal, action, resource) VALUES (?, ?, ?) ON CONFLICT DO NOTHING",
			g.Principal, g.Action, g.Resource); err != nil {
			return err
		}
	}
	if w.Effect != nil {
		if err := exec("UPDATE cards SET effect = ? WHERE id = ?", string(w.Effect), w.Card); err != nil {
			return err
		}
	}
	if w.Unsent {
		if err := exec("UPDATE cards SET unsent = 1 WHERE id = ?", w.Card); err != nil {
			return err
		}
	}
	if w.Request != "" {
		if err := exec("UPDATE grant_requests SET state = ? WHERE id = ? AND state = 'open'",
			w.RequestState, w.Request); err != nil {
			return err
		}
	}
	if w.Release != "" {
		if _, err := messagesqlite.ReleaseIn(ctx, tx, w.Release, w.Marks()); err != nil {
			return err
		}
	}
	if w.Refuse != "" {
		if err := exec("UPDATE messages SET state = 'refused' WHERE id = ? AND state = 'held'", w.Refuse); err != nil {
			return err
		}
	}
	if w.Message == nil {
		return told(ctx, tx, w.Told, "")
	}
	if err := told(ctx, tx, w.Told, w.Message.ID); err != nil {
		return err
	}
	return messagesqlite.AddIn(ctx, tx, *w.Message, w.Bot)
}
