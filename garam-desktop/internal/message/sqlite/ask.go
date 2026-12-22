package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// AddAsk implements message.Repository.
func (r *Repository) AddAsk(ctx context.Context, a message.Ask) error {
	offer, err := json.Marshal(a.Offer)
	if err != nil {
		return errorx.Wrap(err, "keep the ask's application")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, "keep the ask")
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx,
		"UPDATE register_applications SET state = 'withdrawn' WHERE bot = ? AND state = 'open'", a.Bot); err != nil {
		return errorx.Wrap(err, "withdraw the bot's open asks")
	}
	if _, err = tx.ExecContext(ctx,
		"INSERT INTO register_applications (id, bot, question, offer, state, asked_at) VALUES (?, ?, ?, ?, 'open', ?)",
		a.ID, a.Bot, a.Question, string(offer), a.AskedAt.UnixMilli()); err != nil {
		return errorx.Wrap(err, "keep the ask")
	}
	return errorx.Wrap(tx.Commit(), "keep the ask")
}

// ReopenAsk implements message.Repository.
func (r *Repository) ReopenAsk(ctx context.Context, id string) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		"UPDATE register_applications SET state = 'open', choice = '', answered_at = NULL "+
			"WHERE id = ? AND state = 'answered' "+
			"AND NOT EXISTS (SELECT 1 FROM register_applications o WHERE o.bot = register_applications.bot AND o.state = 'open')", id)
	if err != nil {
		return false, errorx.Wrap(err, "open the ask again")
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

const asks = "SELECT id, bot, question, offer, state, choice, asked_at, COALESCE(answered_at, 0) " +
	"FROM register_applications WHERE state = 'open'"

// Asks implements message.Repository.
func (r *Repository) Asks(ctx context.Context) (all []message.Ask, err error) {
	rows, err := r.db.QueryContext(ctx, asks+" ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the asks")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		a, err := ask(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the asks")
		}
		all = append(all, a)
	}
	return all, rows.Err()
}

// OpenAsk implements message.Repository.
func (r *Repository) OpenAsk(ctx context.Context, id string) (message.Ask, error) {
	a, err := ask(r.db.QueryRowContext(ctx, asks+" AND id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return message.Ask{}, message.ErrUnknown
	}
	if err != nil {
		return message.Ask{}, errorx.Wrap(err, "read the ask")
	}
	return a, nil
}

// AnswerAsk implements message.Repository.
func (r *Repository) AnswerAsk(ctx context.Context, a message.Ask) (bool, error) {
	result, err := r.db.ExecContext(ctx,
		"UPDATE register_applications SET state = 'answered', choice = ?, answered_at = ? WHERE id = ? AND state = 'open'",
		a.Choice, a.AnsweredAt.UnixMilli(), a.ID)
	if err != nil {
		return false, errorx.Wrap(err, "answer the ask")
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

func ask(row interface{ Scan(...any) error }) (message.Ask, error) {
	var a message.Ask
	var offer string
	var asked, answered int64
	if err := row.Scan(&a.ID, &a.Bot, &a.Question, &offer, &a.State, &a.Choice, &asked, &answered); err != nil {
		return message.Ask{}, err
	}
	a.Offer = &message.Offer{}
	if err := json.Unmarshal([]byte(offer), a.Offer); err != nil {
		return message.Ask{}, errorx.Wrap(err, "read the ask's application")
	}
	a.Choices = []message.Choice{message.ChoiceRegister, message.ChoiceLeave}
	a.AskedAt = time.UnixMilli(asked).UTC()
	if answered != 0 {
		a.AnsweredAt = time.UnixMilli(answered).UTC()
	}
	return a, nil
}
