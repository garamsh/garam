package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

const suggestionColumns = "id, document, author, version, span_start, span_end, old, new, note, state, " +
	"decided_by, created_at, decided_at"

// AddSuggestion implements document.Repository.
func (r *Repository) AddSuggestion(ctx context.Context, s document.Suggestion) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO document_suggestions ("+suggestionColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		s.ID, s.Document, s.Author, s.Version, s.At.Start, s.At.End, s.Old, s.New, s.Note, string(s.State),
		s.DecidedBy, s.CreatedAt.UnixNano(), nanos(s.DecidedAt))
	if err != nil {
		return errorx.Wrap(err, "keep the suggestion")
	}
	return nil
}

// Suggestions implements document.Repository.
func (r *Repository) Suggestions(ctx context.Context, id string) (all []document.Suggestion, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+suggestionColumns+" FROM document_suggestions WHERE document = ? AND state = 'open' ORDER BY seq",
		id)
	if err != nil {
		return nil, errorx.Wrap(err, "list the suggestions")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []document.Suggestion{}
	for rows.Next() {
		var s document.Suggestion
		if err := scanSuggestion(rows, &s); err != nil {
			return nil, errorx.Wrap(err, "list the suggestions")
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

// Suggestion implements document.Repository.
func (r *Repository) Suggestion(ctx context.Context, id string) (document.Suggestion, error) {
	var s document.Suggestion
	err := scanSuggestion(r.db.QueryRowContext(ctx,
		"SELECT "+suggestionColumns+" FROM document_suggestions WHERE id = ?", id), &s)
	if errors.Is(err, sql.ErrNoRows) {
		return document.Suggestion{}, document.ErrUnknownSuggestion
	}
	if err != nil {
		return document.Suggestion{}, errorx.Wrap(err, "read the suggestion")
	}
	return s, nil
}

// Decide implements document.Repository.
func (r *Repository) Decide(ctx context.Context, d document.Decision) error {
	return r.inTx(ctx, "decide", func(tx *sql.Tx) error { return decide(ctx, tx, d) })
}

func decide(ctx context.Context, tx *sql.Tx, d document.Decision) error {
	table, id := "document_suggestions", d.Suggestion
	if d.Copy != "" {
		table, id = "document_copies", d.Copy
	}
	result, err := tx.ExecContext(ctx,
		"UPDATE "+table+" SET state = ?, decided_by = ?, decided_at = ? WHERE id = ? AND state = 'open'",
		string(d.State), d.By, d.At.UnixNano(), id)
	if err != nil {
		return err
	}
	decided, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if decided == 0 {
		return document.ErrDecided
	}
	return nil
}

func scanSuggestion(row interface{ Scan(...any) error }, s *document.Suggestion) error {
	var state string
	var created, decided int64
	err := row.Scan(&s.ID, &s.Document, &s.Author, &s.Version, &s.At.Start, &s.At.End, &s.Old, &s.New,
		&s.Note, &state, &s.DecidedBy, &created, &decided)
	if err != nil {
		return err
	}
	s.State, s.CreatedAt, s.DecidedAt = document.State(state), unix(created), unix(decided)
	return nil
}
