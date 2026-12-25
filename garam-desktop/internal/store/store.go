// Package store opens the hub's database and brings its schema up to
// date (ADR-0219 decision 1). The database holds one person's and their
// bots' records, so only that person may read it.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// ErrNewerSchema is a database a later version of the app has written.
var ErrNewerSchema = errors.New("the hub's database was written by a newer app")

// Path is where the database lies: under $XDG_DATA_HOME, or
// ~/.local/share where that is unset or relative (XDG base directory
// specification).
func Path(getenv func(string) string, home func() (string, error)) (string, error) {
	data := getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		dir, err := home()
		if err != nil {
			return "", fmt.Errorf("find the home directory: %w", err)
		}
		data = filepath.Join(dir, ".local", "share")
	}
	return filepath.Join(data, "garam", "desktop", "hub.db"), nil
}

// Open opens the database at path, creating it and its directory, and
// runs the migrations it lacks. The directory is 0700 and the file
// 0600, whatever they were.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if err := private(path); err != nil {
		return nil, err
	}
	// secure_delete overwrites what is deleted, so that a deleted chat's
	// words do not stay in the file's free pages.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"+
		"&_pragma=foreign_keys(1)&_pragma=secure_delete(1)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate %q: %w", path, err), db.Close())
	}
	// An app that ended without closing leaves what it wrote, the words
	// it deleted since among it, in the write-ahead log.
	if _, err := db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return nil, errors.Join(fmt.Errorf("empty the log of %q: %w", path, err), db.Close())
	}
	return db, nil
}

// private creates the database's directory and file with their modes.
// SQLite gives its journal files the database's own mode.
func private(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create the hub's directory: %w", err)
	}
	if err := os.Chmod(dir, dirMode); err != nil {
		return fmt.Errorf("close the hub's directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return fmt.Errorf("create the hub's database: %w", err)
	}
	if err := errors.Join(f.Chmod(fileMode), f.Close()); err != nil {
		return fmt.Errorf("close the hub's database to others: %w", err)
	}
	return nil
}

// Form is the number of the form this version keeps the database in,
// which is the user_version it leaves, and the oldest form whose version
// still opens it: step refuses any database newer than its own.
func Form() (writes, oldestReader int, err error) {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	return len(files), len(files), err
}

// migrate applies, in the order of their names, the migrations after
// the database's user_version, each in a transaction of its own.
func migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	for {
		done, err := step(ctx, db, files)
		if err != nil || done {
			return err
		}
	}
}

// step applies the next migration, and reports that none is left.
func step(ctx context.Context, db *sql.DB, files []string) (bool, error) {
	// A migration that rebuilds a table drops it while others refer to
	// it, which with foreign keys on deletes what cascades from it. The
	// pragma is the connection's and the pool holds one.
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return false, err
	}
	defer func() { _, _ = db.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON") }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return false, err
	}
	switch {
	case version > len(files):
		return false, ErrNewerSchema
	case version == len(files):
		return true, nil
	}
	statements, err := migrations.ReadFile(files[version])
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, string(statements)); err != nil {
		return false, fmt.Errorf("%s: %w", files[version], err)
	}
	// A pragma takes no parameter.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
		return false, err
	}
	return false, tx.Commit()
}
