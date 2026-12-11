package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Ask implements message.Repository.
func (r *Repository) Ask(ctx context.Context, q message.Request) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO grant_requests (id, principal, action, resource, state, asked_at) "+
			"VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
		q.ID, q.Principal, q.Action, q.Resource, q.State, q.AskedAt.UnixMilli())
	if err != nil {
		return errorx.Wrap(err, "keep the grant request")
	}
	return nil
}

const requests = "SELECT id, principal, action, resource, state, asked_at FROM grant_requests WHERE state = 'open'"

// Requests implements message.Repository.
func (r *Repository) Requests(ctx context.Context) (all []message.Request, err error) {
	rows, err := r.db.QueryContext(ctx, requests+" ORDER BY asked_at, rowid")
	if err != nil {
		return nil, errorx.Wrap(err, "list the grant requests")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		q, err := request(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the grant requests")
		}
		all = append(all, q)
	}
	return all, rows.Err()
}

// Request implements message.Repository.
func (r *Repository) Request(ctx context.Context, id string) (message.Request, error) {
	q, err := request(r.db.QueryRowContext(ctx, requests+" AND id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return message.Request{}, message.ErrUnknown
	}
	if err != nil {
		return message.Request{}, errorx.Wrap(err, "read the grant request")
	}
	return q, nil
}

// Answer implements message.Repository.
func (r *Repository) Answer(ctx context.Context, id string, state message.RequestState) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE grant_requests SET state = ? WHERE id = ? AND state = 'open'", state, id)
	if err != nil {
		return errorx.Wrap(err, "answer the grant request")
	}
	return nil
}

// AnswerAll implements message.Repository.
func (r *Repository) AnswerAll(
	ctx context.Context, action permission.Action, resource string, state message.RequestState,
) error {
	_, err := r.db.ExecContext(ctx,
		"UPDATE grant_requests SET state = ? WHERE action = ? AND resource = ? AND state = 'open'",
		state, action, resource)
	if err != nil {
		return errorx.Wrap(err, "answer the grant requests")
	}
	return nil
}

func request(row interface{ Scan(...any) error }) (message.Request, error) {
	var q message.Request
	var askedAt int64
	if err := row.Scan(&q.ID, &q.Principal, &q.Action, &q.Resource, &q.State, &askedAt); err != nil {
		return message.Request{}, err
	}
	q.AskedAt = time.UnixMilli(askedAt).UTC()
	return q, nil
}
