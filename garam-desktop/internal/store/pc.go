package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
)

// PC answers the ID of this PC, drawn at random the first time it is
// asked for and kept in the hub's database (ADR-0398 decision 15).
func PC(ctx context.Context, db *sql.DB) (string, error) {
	if _, err := db.ExecContext(ctx, "INSERT OR IGNORE INTO pc (only, id) VALUES (1, ?)", rand.Text()); err != nil {
		return "", fmt.Errorf("keep the PC's ID: %w", err)
	}
	var id string
	if err := db.QueryRowContext(ctx, "SELECT id FROM pc").Scan(&id); err != nil {
		return "", fmt.Errorf("read the PC's ID: %w", err)
	}
	return id, nil
}
