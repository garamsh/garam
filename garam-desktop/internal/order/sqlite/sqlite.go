// Package sqlite keeps the Store's orders in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the order.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ order.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const columns = `id, product, organization, orderer, title, request, item, placed_at,
	COALESCE(result, ''), COALESCE(delivered_at, 0)`

// Add implements order.Repository.
func (r *Repository) Add(ctx context.Context, o order.Record) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO orders (id, product, organization, orderer, title, request, item, placed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ID, o.Product, o.Organization, o.Orderer, o.Title, o.Request, o.Item, o.PlacedAt.UnixNano()); err != nil {
		return errorx.Wrap(err, "keep the order")
	}
	return nil
}

// Order implements order.Repository.
func (r *Repository) Order(ctx context.Context, id string) (order.Record, error) {
	o, err := scan(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM orders WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return order.Record{}, order.ErrUnknown
	}
	if err != nil {
		return order.Record{}, errorx.Wrap(err, "read the order")
	}
	return o, nil
}

// Orders implements order.Repository.
func (r *Repository) Orders(ctx context.Context, orderer, organization string) (all []order.Record, err error) {
	query, arg := "SELECT "+columns+" FROM orders WHERE orderer = ? ORDER BY seq DESC", orderer
	if orderer == "" {
		query, arg = "SELECT "+columns+" FROM orders WHERE organization = ? ORDER BY seq DESC", organization
	}
	rows, err := r.db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, errorx.Wrap(err, "list the orders")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []order.Record{}
	for rows.Next() {
		o, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the orders")
		}
		all = append(all, o)
	}
	return all, rows.Err()
}

// Deliver implements order.Repository.
func (r *Repository) Deliver(ctx context.Context, id, result string, at time.Time) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE orders SET result = ?, delivered_at = ? WHERE id = ? AND delivered_at IS NULL",
		result, at.UnixNano(), id); err != nil {
		return errorx.Wrap(err, "keep the delivery")
	}
	return nil
}

// Remove implements order.Repository.
func (r *Repository) Remove(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM orders WHERE id = ?", id); err != nil {
		return errorx.Wrap(err, "forget the order")
	}
	return nil
}

// OfProduct implements order.Repository.
func (r *Repository) OfProduct(ctx context.Context, product string) (all []order.Record, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM orders WHERE product = ? ORDER BY seq DESC", product)
	if err != nil {
		return nil, errorx.Wrap(err, "list the orders of the product")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []order.Record{}
	for rows.Next() {
		o, err := scan(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the orders of the product")
		}
		all = append(all, o)
	}
	return all, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

func scan(row scanner) (order.Record, error) {
	var o order.Record
	var placed, delivered int64
	err := row.Scan(&o.ID, &o.Product, &o.Organization, &o.Orderer, &o.Title, &o.Request, &o.Item, &placed,
		&o.Result, &delivered)
	o.PlacedAt = time.Unix(0, placed)
	if delivered != 0 {
		o.DeliveredAt = time.Unix(0, delivered)
	}
	return o, err
}
