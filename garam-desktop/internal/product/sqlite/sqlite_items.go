package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

const itemColumns = "id, product, process, COALESCE(parent, ''), title, content, state, changed_at"

// AddItem implements product.Repository.
func (r *Repository) AddItem(ctx context.Context, i product.Item, rec product.Record) error {
	return r.inTx(ctx, "keep the item", func(tx *sql.Tx) error {
		if _, err := processRow(ctx, tx, i.Process); err != nil {
			return err
		}
		if err := keepItem(ctx, tx, i); err != nil {
			return err
		}
		return keepRecord(ctx, tx, rec)
	})
}

// Items implements product.Repository.
func (r *Repository) Items(ctx context.Context, f product.Filter) ([]product.Item, error) {
	var (
		where []string
		args  []any
	)
	for column, value := range map[string]string{
		"product": f.Product, "process": f.Process, "state": string(f.State),
	} {
		if value != "" {
			where = append(where, column+" = ?")
			args = append(args, value)
		}
	}
	if f.Organizations != nil {
		marks := strings.TrimSuffix(strings.Repeat("?, ", len(f.Organizations)), ", ")
		where = append(where, "product IN (SELECT id FROM products WHERE organization IN ("+marks+"))")
		for _, o := range f.Organizations {
			args = append(args, o)
		}
	}
	clause := ""
	if len(where) > 0 {
		clause = "WHERE " + strings.Join(where, " AND ")
	}
	all, err := items(ctx, r.db, clause, args...)
	if err != nil {
		return nil, errorx.Wrap(err, "list the items")
	}
	return all, nil
}

// Item implements product.Repository.
func (r *Repository) Item(ctx context.Context, id string) (product.Item, []product.Move, error) {
	i, err := itemRow(ctx, r.db, id)
	if err != nil {
		return product.Item{}, nil, err
	}
	moves, err := moves(ctx, r.db, id)
	if err != nil {
		return product.Item{}, nil, errorx.Wrap(err, "read the item's moves")
	}
	return i, moves, nil
}

// Advance implements product.Repository. The transaction is immediate,
// as store opens the database, so no process writes between its read
// and its write.
func (r *Repository) Advance(
	ctx context.Context, id string, step func(product.Family) (product.Change, error),
) error {
	return r.inTx(ctx, "move the item", func(tx *sql.Tx) error {
		var (
			f   product.Family
			err error
		)
		if f.Item, err = itemRow(ctx, tx, id); err != nil {
			return err
		}
		if f.Item.Parent != "" {
			if f.Parent, err = itemRow(ctx, tx, f.Item.Parent); err != nil {
				return err
			}
			if f.Siblings, err = items(ctx, tx, "WHERE parent = ?", f.Item.Parent); err != nil {
				return err
			}
		}
		c, err := step(f)
		if err != nil {
			return err
		}
		for _, i := range c.Items {
			if err := keepItem(ctx, tx, i); err != nil {
				return err
			}
		}
		for _, rec := range c.Records {
			if err := keepRecord(ctx, tx, rec); err != nil {
				return err
			}
		}
		return nil
	})
}

// Unwoken implements product.Repository.
func (r *Repository) Unwoken(ctx context.Context) (all []product.Wake, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, actor, task, from_owner, to_owner, item, wake_text FROM moves WHERE woken IS NULL ORDER BY seq")
	if err != nil {
		return nil, errorx.Wrap(err, "list the wakes not answered")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []product.Wake{}
	for rows.Next() {
		var w product.Wake
		if err := rows.Scan(&w.ID, &w.Actor, &w.Task, &w.From, &w.To, &w.Item, &w.Text); err != nil {
			return nil, errorx.Wrap(err, "list the wakes not answered")
		}
		all = append(all, w)
	}
	return all, rows.Err()
}

// Woke implements product.Repository.
func (r *Repository) Woke(ctx context.Context, id string, w product.Woken) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE moves SET woken = ? WHERE id = ? AND woken IS NULL", string(w), id); err != nil {
		return errorx.Wrap(err, "keep the wake's outcome")
	}
	return nil
}

// Decided implements product.Repository.
func (r *Repository) Decided(ctx context.Context, id string, w product.Woken) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE moves SET woken = ? WHERE id = ? AND woken = ?", string(w), id, string(product.WokenHeld)); err != nil {
		return errorx.Wrap(err, "keep what the owner made of the held wake")
	}
	return nil
}

// keepItem adds i, or makes the item it is what i says.
func keepItem(ctx context.Context, tx *sql.Tx, i product.Item) error {
	var parent any
	if i.Parent != "" {
		parent = i.Parent
	}
	_, err := tx.ExecContext(ctx,
		"INSERT INTO items (id, product, process, parent, title, content, state, changed_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET "+
			"process = excluded.process, title = excluded.title, content = excluded.content, "+
			"state = excluded.state, changed_at = excluded.changed_at",
		i.ID, i.Product, i.Process, parent, i.Title, i.Content, string(i.State), i.ChangedAt.UnixNano())
	return err
}

// keepRecord adds the move rec, with the wake it asks.
func keepRecord(ctx context.Context, tx *sql.Tx, rec product.Record) error {
	to, err := json.Marshal(rec.Move.To)
	if err != nil {
		return err
	}
	var woken any
	if rec.Move.Woken != "" {
		woken = string(rec.Move.Woken)
	}
	_, err = tx.ExecContext(ctx,
		"INSERT INTO moves (id, item, from_process, to_processes, actor, moved_at, task, from_owner, to_owner, "+
			"wake_text, woken) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		rec.Move.ID, rec.Move.Item, rec.Move.From, string(to), rec.Move.By, rec.Move.At.UnixNano(),
		rec.Wake.Task, rec.Wake.From, rec.Wake.To, rec.Wake.Text, woken)
	return err
}

func itemRow(ctx context.Context, q querier, id string) (product.Item, error) {
	found, err := items(ctx, q, "WHERE id = ?", id)
	if err != nil {
		return product.Item{}, errorx.Wrap(err, "read the item")
	}
	if len(found) == 0 {
		return product.Item{}, product.ErrUnknownItem
	}
	return found[0], nil
}

// items answers the items where picks, in the order they were made,
// each with its sub-items.
func items(ctx context.Context, q querier, where string, args ...any) (all []product.Item, err error) {
	rows, err := q.QueryContext(ctx, "SELECT "+itemColumns+" FROM items "+where+" ORDER BY seq", args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []product.Item{}
	for rows.Next() {
		var (
			i       product.Item
			state   string
			changed int64
		)
		if err := rows.Scan(&i.ID, &i.Product, &i.Process, &i.Parent, &i.Title, &i.Content, &state, &changed); err != nil {
			return nil, err
		}
		i.State, i.ChangedAt = product.State(state), time.Unix(0, changed).UTC()
		all = append(all, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for n := range all {
		if all[n].SubItems, err = column(ctx, q,
			"SELECT id FROM items WHERE parent = ? ORDER BY seq", all[n].ID); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// moves answers the item's moves, the first first.
func moves(ctx context.Context, q querier, item string) (all []product.Move, err error) {
	rows, err := q.QueryContext(ctx,
		"SELECT id, item, from_process, to_processes, actor, moved_at, COALESCE(woken, '') FROM moves "+
			"WHERE item = ? ORDER BY seq", item)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []product.Move{}
	for rows.Next() {
		var (
			m     product.Move
			to    string
			at    int64
			woken string
		)
		if err := rows.Scan(&m.ID, &m.Item, &m.From, &to, &m.By, &at, &woken); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(to), &m.To); err != nil {
			return nil, err
		}
		m.At, m.Woken = time.Unix(0, at).UTC(), product.Woken(woken)
		all = append(all, m)
	}
	return all, rows.Err()
}
