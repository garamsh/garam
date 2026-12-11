// Package sqlite keeps products in the hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/garamsh/garam/garam-desktop/internal/product"
	"github.com/garamsh/garam/lib/errorx"
)

// Repository is the product.Repository over the hub's database.
type Repository struct {
	db *sql.DB
}

var _ product.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// querier is the database or a transaction on it.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// AddProduct implements product.Repository.
func (r *Repository) AddProduct(ctx context.Context, p product.Product) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO products (id, name, manager, organization, promotion_title, promotion_summary,
			promotion_introduction, promotion_image, published) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Manager, p.Organization, p.Promotion.Title, p.Promotion.Summary,
		p.Promotion.Introduction, p.Promotion.Image, p.Published); err != nil {
		return errorx.Wrap(err, "keep the product")
	}
	return nil
}

// ChangeProduct implements product.Repository.
func (r *Repository) ChangeProduct(ctx context.Context, p product.Product) error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE products SET name = ?, manager = ? WHERE id = ?", p.Name, p.Manager, p.ID)
	if err != nil {
		return errorx.Wrap(err, "change the product")
	}
	return changed(result, product.ErrUnknownProduct, "change the product")
}

// SetPromotion implements product.Repository.
func (r *Repository) SetPromotion(ctx context.Context, id string, p product.Promotion) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE products SET promotion_title = ?, promotion_summary = ?, promotion_introduction = ?,
			promotion_image = ? WHERE id = ?`,
		p.Title, p.Summary, p.Introduction, p.Image, id)
	if err != nil {
		return errorx.Wrap(err, "keep the promotion")
	}
	return changed(result, product.ErrUnknownProduct, "keep the promotion")
}

// SetPublished implements product.Repository.
func (r *Repository) SetPublished(ctx context.Context, id string, published bool) error {
	result, err := r.db.ExecContext(ctx, "UPDATE products SET published = ? WHERE id = ?", published, id)
	if err != nil {
		return errorx.Wrap(err, "change whether the product is published")
	}
	return changed(result, product.ErrUnknownProduct, "change whether the product is published")
}

// Adopt implements product.Repository.
func (r *Repository) Adopt(ctx context.Context, organization string) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE products SET organization = ? WHERE organization = ''", organization); err != nil {
		return errorx.Wrap(err, "give the products an organization")
	}
	return nil
}

// RemoveProduct implements product.Repository.
func (r *Repository) RemoveProduct(ctx context.Context, id string) error {
	return r.inTx(ctx, "remove the product", func(tx *sql.Tx) error {
		if _, err := productRow(ctx, tx, id); err != nil {
			return err
		}
		for _, statement := range []string{
			"DELETE FROM moves WHERE item IN (SELECT id FROM items WHERE product = ?)",
			"DELETE FROM items WHERE product = ?",
			"DELETE FROM process_next WHERE process IN (SELECT id FROM processes WHERE product = ?)",
			"DELETE FROM processes WHERE product = ?",
			"DELETE FROM products WHERE id = ?",
		} {
			if _, err := tx.ExecContext(ctx, statement, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Products implements product.Repository.
func (r *Repository) Products(ctx context.Context, organization string) (all []product.Product, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+productColumns+
		" FROM products WHERE organization = ? ORDER BY name, seq", organization)
	if err != nil {
		return nil, errorx.Wrap(err, "list the products")
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []product.Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, errorx.Wrap(err, "list the products")
		}
		all = append(all, p)
	}
	return all, rows.Err()
}

// Product implements product.Repository.
func (r *Repository) Product(ctx context.Context, id string) (product.Product, []product.Process, error) {
	p, err := productRow(ctx, r.db, id)
	if err != nil {
		return product.Product{}, nil, err
	}
	processes, err := processes(ctx, r.db, "WHERE product = ?", id)
	if err != nil {
		return product.Product{}, nil, errorx.Wrap(err, "read the product's processes")
	}
	return p, processes, nil
}

// AddProcess implements product.Repository.
func (r *Repository) AddProcess(ctx context.Context, p product.Process) error {
	return r.inTx(ctx, "keep the process", func(tx *sql.Tx) error {
		if _, err := productRow(ctx, tx, p.Product); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO processes (id, product, name, owner) VALUES (?, ?, ?, ?)",
			p.ID, p.Product, p.Name, p.Owner); err != nil {
			return err
		}
		return keepNext(ctx, tx, p)
	})
}

// ChangeProcess implements product.Repository.
func (r *Repository) ChangeProcess(ctx context.Context, p product.Process) error {
	return r.inTx(ctx, "change the process", func(tx *sql.Tx) error {
		kept, err := processRow(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		p.Product = kept.Product
		if _, err := tx.ExecContext(ctx,
			"UPDATE processes SET name = ?, owner = ? WHERE id = ?", p.Name, p.Owner, p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM process_next WHERE process = ?", p.ID); err != nil {
			return err
		}
		return keepNext(ctx, tx, p)
	})
}

// RemoveProcess implements product.Repository.
func (r *Repository) RemoveProcess(ctx context.Context, id string) error {
	return r.inTx(ctx, "remove the process", func(tx *sql.Tx) error {
		if _, err := processRow(ctx, tx, id); err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM items WHERE process = ?) OR EXISTS (SELECT 1 FROM process_next WHERE next = ?)",
			id, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return product.ErrInUse
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM process_next WHERE process = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM processes WHERE id = ?", id)
		return err
	})
}

// Process implements product.Repository.
func (r *Repository) Process(ctx context.Context, id string) (product.Process, error) {
	return processRow(ctx, r.db, id)
}

// inTx runs do in a transaction, immediate as store opens the database,
// and commits it where do answers nil. An error that carries a kind, as
// the product domain's do, is answered as it is; any other is wrapped
// in what.
func (r *Repository) inTx(ctx context.Context, what string, do func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	defer func() { _ = tx.Rollback() }()
	err = do(tx)
	if err == nil {
		err = tx.Commit()
	}
	var kinded errorx.Error
	if err != nil && !errors.As(err, &kinded) {
		return errorx.Wrap(err, what)
	}
	return err
}

// keepNext keeps p's next processes, each another process of p's
// product.
func keepNext(ctx context.Context, tx *sql.Tx, p product.Process) error {
	for position, next := range p.Next {
		var of string
		err := tx.QueryRowContext(ctx, "SELECT product FROM processes WHERE id = ?", next).Scan(&of)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (of != p.Product || next == p.ID) {
			return fmt.Errorf("%w: %q", product.ErrNext, next)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO process_next (process, next, position) VALUES (?, ?, ?)", p.ID, next, position); err != nil {
			return err
		}
	}
	return nil
}

// productColumns are the columns scanProduct reads, in its order.
const productColumns = `id, name, manager, organization, promotion_title, promotion_summary,
	promotion_introduction, promotion_image, published`

// scanner is a row or the rows' current row.
type scanner interface{ Scan(dest ...any) error }

func scanProduct(row scanner) (product.Product, error) {
	var p product.Product
	err := row.Scan(&p.ID, &p.Name, &p.Manager, &p.Organization, &p.Promotion.Title, &p.Promotion.Summary,
		&p.Promotion.Introduction, &p.Promotion.Image, &p.Published)
	return p, err
}

func productRow(ctx context.Context, q querier, id string) (product.Product, error) {
	p, err := scanProduct(q.QueryRowContext(ctx, "SELECT "+productColumns+" FROM products WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return product.Product{}, product.ErrUnknownProduct
	}
	if err != nil {
		return product.Product{}, errorx.Wrap(err, "read the product")
	}
	return p, nil
}

func processRow(ctx context.Context, q querier, id string) (product.Process, error) {
	found, err := processes(ctx, q, "WHERE id = ?", id)
	if err != nil {
		return product.Process{}, errorx.Wrap(err, "read the process")
	}
	if len(found) == 0 {
		return product.Process{}, product.ErrUnknownProcess
	}
	return found[0], nil
}

// processes answers the processes where picks, in the order they were
// added, each with its next processes.
func processes(ctx context.Context, q querier, where string, args ...any) (all []product.Process, err error) {
	rows, err := q.QueryContext(ctx, "SELECT id, product, name, owner FROM processes "+where+" ORDER BY seq", args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []product.Process{}
	for rows.Next() {
		p := product.Process{Next: []string{}}
		if err := rows.Scan(&p.ID, &p.Product, &p.Name, &p.Owner); err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Next, err = column(ctx, q,
			"SELECT next FROM process_next WHERE process = ? ORDER BY position", all[i].ID); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// column answers the one column query reads, non-nil.
func column(ctx context.Context, q querier, query string, args ...any) (all []string, err error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	all = []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		all = append(all, s)
	}
	return all, rows.Err()
}

// changed answers none where result changed no row, and nil otherwise.
func changed(result sql.Result, none error, what string) error {
	n, err := result.RowsAffected()
	if err != nil {
		return errorx.Wrap(err, what)
	}
	if n == 0 {
		return none
	}
	return nil
}
