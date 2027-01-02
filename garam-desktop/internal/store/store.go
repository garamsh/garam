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

	"github.com/garamsh/garam/garam-desktop/internal/folders"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// oldestReader is the oldest form whose version works on what this one
// writes. The version of form 68 is the first that opens a database of
// a later form. A migration that does more than add a table, an index,
// or a column that a row may be written without, such as one that drops
// a column or gives its values another meaning, raises this to its own
// form. ADR-0395 has such a change made over two releases. It is raised
// too where a version before would open what this one keeps and not act
// on it as this one does, as one that does not run workers as this one
// would.
const oldestReader = 130

// ErrNewerSchema is a database a later version of the app has written
// in a form that this one cannot work on.
var ErrNewerSchema = errors.New("the hub's database was written by a newer app")

// Path is where the database lies, in the app's data folder.
func Path(getenv func(string) string, home func() (string, error)) (string, error) {
	data, err := folders.Data(folders.Env{Getenv: getenv, Home: home})
	if err != nil {
		return "", fmt.Errorf("find the app's data folder: %w", err)
	}
	return filepath.Join(data, "hub.db"), nil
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
// still opens it.
func Form() (writes, oldest int, err error) {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	return len(files), oldestReader, err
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
		readable, err := readableBy(ctx, tx, len(files))
		if err != nil {
			return false, err
		}
		if !readable {
			return false, ErrNewerSchema
		}
		return true, nil
	case version == len(files):
		if err := recordOldest(ctx, tx); err != nil {
			return false, err
		}
		return true, tx.Commit()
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
	// With each, so that one cut off after it is not taken for a form it
	// is no longer in.
	if err := recordOldest(ctx, tx); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// recordOldest keeps oldestReader in the database, for a version before
// this one that opens it. The table is made here and not by a migration,
// since it belongs to no form.
func recordOldest(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS oldest_reader (form INTEGER NOT NULL) STRICT"); err != nil {
		return fmt.Errorf("record the oldest form that reads the database: %w", err)
	}
	var recorded int
	err := tx.QueryRowContext(ctx, "SELECT form FROM oldest_reader").Scan(&recorded)
	if err == nil && recorded == oldestReader {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM oldest_reader"); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO oldest_reader (form) VALUES (?)", oldestReader)
	return err
}

// readableBy says whether a newer version recorded that one of the form
// works on what it left.
func readableBy(ctx context.Context, tx *sql.Tx, form int) (bool, error) {
	var there int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'oldest_reader'").Scan(&there); err != nil || there == 0 {
		return false, err
	}
	var oldest int
	err := tx.QueryRowContext(ctx, "SELECT form FROM oldest_reader").Scan(&oldest)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && oldest <= form, err
}
