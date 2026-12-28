// Package sqlite keeps what this PC knows of its owner's devices in the
// hub's database.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/lib/errorx"
	format "github.com/garamsh/garam/lib/remote"
)

// Repository is the remote.Repository over the hub's database.
type Repository struct{ db *sql.DB }

var _ remote.Repository = (*Repository)(nil)

// New returns the repository over db, which store opened.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// millis is t as it is kept, 0 for no time.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func at(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Use implements remote.Repository.
func (r *Repository) Use(ctx context.Context) (remote.Use, error) {
	var u remote.Use
	var removed int64
	var by []byte
	err := r.db.QueryRowContext(ctx, "SELECT is_on, stopped, removed_at, stopped_by, web, agreed_at, claimed FROM remote_use").
		Scan(&u.On, &u.Stopped, &removed, &by, &u.Web, &u.Agreed, &u.Claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return remote.Use{}, nil
	}
	u.Removed = at(removed)
	copy(u.By[:], by)
	return u, errorx.Wrap(err, "read whether remote use is on")
}

const turnOn = "INSERT INTO remote_use (id, is_on) VALUES (1, 1) ON CONFLICT (id) DO UPDATE SET is_on = 1, removed_at = 0"

// TurnOn implements remote.Repository.
func (r *Repository) TurnOn(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, turnOn)
	return errorx.Wrap(err, "keep that remote use is on")
}

// TurnOff implements remote.Repository.
func (r *Repository) TurnOff(ctx context.Context) error {
	return r.within(ctx, "keep that remote use is off", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE remote_use SET is_on = 0"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, notBegun)
		return err
	})
}

// notBegun has no words that wait begin any more.
const notBegun = "UPDATE remote_said SET state = 'undelivered', body = '' WHERE state = 'waiting'"

// Claimed implements remote.Repository.
func (r *Repository) Claimed(ctx context.Context, session string) error {
	return errorx.Wrap(r.use(ctx, "claimed = ?", session), "keep which session is this PC")
}

// Stop implements remote.Repository.
func (r *Repository) Stop(ctx context.Context, why remote.Stopped) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO remote_use (id, stopped) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET stopped = excluded.stopped, stopped_by = NULL", why)
	return errorx.Wrap(err, "keep that remote use was stopped")
}

// Go implements remote.Repository.
func (r *Repository) Go(ctx context.Context, from remote.Use) error {
	var by []byte
	if from.By != (format.Hash{}) {
		by = from.By[:]
	}
	_, err := r.db.ExecContext(ctx, "UPDATE remote_use SET stopped = '', stopped_by = NULL WHERE stopped = ? AND stopped_by IS ?", from.Stopped, by)
	return errorx.Wrap(err, "keep that remote use goes on")
}

// Tries implements remote.Repository.
func (r *Repository) Tries(ctx context.Context) (format.Tries, error) {
	var kept string
	err := r.db.QueryRowContext(ctx, "SELECT tries FROM remote_use").Scan(&kept)
	if errors.Is(err, sql.ErrNoRows) || err == nil && kept == "" {
		return format.Tries{}, nil
	}
	var tries format.Tries
	if err == nil {
		err = json.Unmarshal([]byte(kept), &tries)
	}
	return tries, errorx.Wrap(err, "read the wrong numbers typed")
}

// KeepTries implements remote.Repository.
func (r *Repository) KeepTries(ctx context.Context, tries format.Tries) error {
	kept, err := json.Marshal(tries)
	if err == nil {
		_, err = r.db.ExecContext(ctx, "INSERT INTO remote_use (id, tries) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET tries = excluded.tries", string(kept))
	}
	return errorx.Wrap(err, "keep the wrong numbers typed")
}

// Devices implements remote.Repository.
func (r *Repository) Devices(ctx context.Context, state remote.State) ([]remote.Own, error) {
	return collect(ctx, r.db, "read this PC's devices", func(scan func(...any) error) (remote.Own, error) {
		var o remote.Own
		var device, entry, signature []byte
		err := scan(&o.Folder, &o.State, &o.Account, &device, &entry, &signature)
		copy(o.Device[:], device)
		if entry != nil {
			o.Entry = &format.Signed{Document: entry, Signature: signature}
		}
		return o, err
	}, "SELECT folder, state, account, device, entry, entry_signature FROM remote_devices WHERE state = ? ORDER BY folder", state)
}

// Make implements remote.Repository.
func (r *Repository) Make(ctx context.Context, folder, account string) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO remote_devices (folder, state, account, device) VALUES (?, ?, ?, x'')", folder, remote.StateMade, account)
	return errorx.Wrap(err, "keep a new device")
}

// Identify implements remote.Repository.
func (r *Repository) Identify(ctx context.Context, folder string, id format.Hash, entry *format.Signed) error {
	var document, signature []byte
	if entry != nil {
		document, signature = entry.Document, entry.Signature
	}
	return r.one(ctx, r.db, "keep the ID of a new device",
		"UPDATE remote_devices SET device = ?, entry = ?, entry_signature = ? WHERE folder = ? AND state = ?",
		id[:], document, signature, folder, remote.StateMade)
}

// List implements remote.Repository.
func (r *Repository) List(ctx context.Context, folder string, f remote.Followed, own remote.Document) error {
	return r.within(ctx, "keep the list this PC follows", func(tx *sql.Tx) error {
		if err := r.endListed(ctx, tx); err != nil {
			return err
		}
		err := r.one(ctx, tx, "list a device", "UPDATE remote_devices SET state = ?, entry = NULL, entry_signature = NULL WHERE folder = ? AND state = ?",
			remote.StateListed, folder, remote.StateMade)
		if err != nil {
			return err
		}
		if err := follow(ctx, tx, folder, f.Entries, f.Leavings); err != nil {
			return err
		}
		if err := keepDocument(ctx, tx, folder, own); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, turnOn); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE remote_use SET stopped = '', web = 0")
		return err
	})
}

// endListed ends the device this PC was.
func (r *Repository) endListed(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "UPDATE remote_devices SET state = ? WHERE state = ?", remote.StateEnded, remote.StateListed); err != nil {
		return err
	}
	return dropFollowed(ctx, tx)
}

// dropFollowed deletes what the devices that ended followed. The numbers
// of their receiving keys stay until the keys are deleted, and what they
// wrote that has not begun will not.
func dropFollowed(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"remote_entries", "remote_leavings", "remote_key_documents", "remote_wrote", "remote_peers"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE folder IN (SELECT folder FROM remote_devices WHERE state = ?)", remote.StateEnded); err != nil {
			return err
		}
	}
	return dropWaiting(ctx, tx)
}

// dropWaiting has no words begin whose device nothing is kept of.
func dropWaiting(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, notBegun+" AND NOT EXISTS (SELECT 1 FROM remote_peers p WHERE p.device = remote_said.device)")
	return err
}

// End implements remote.Repository.
func (r *Repository) End(ctx context.Context, folder string, removed time.Time) error {
	return r.within(ctx, "end a device", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE remote_use SET is_on = 0, web = 0, stopped = '', removed_at = ? "+
			"WHERE EXISTS (SELECT 1 FROM remote_devices WHERE folder = ? AND state = ?)", millis(removed), folder, remote.StateListed)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE remote_devices SET state = ? WHERE folder = ?", remote.StateEnded, folder); err != nil {
			return err
		}
		return dropFollowed(ctx, tx)
	})
}

// Forget implements remote.Repository.
func (r *Repository) Forget(ctx context.Context, folder string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_devices WHERE folder = ? AND state = ?", folder, remote.StateEnded)
	return errorx.Wrap(err, "forget a device that ended")
}

// Followed implements remote.Repository.
func (r *Repository) Followed(ctx context.Context, folder string) (remote.Followed, error) {
	entries, err := collect(ctx, r.db, "read the list of devices", func(scan func(...any) error) (remote.Entry, error) {
		var e remote.Entry
		return e, scan((*[]byte)(&e.Document), (*[]byte)(&e.Signature), &e.Told)
	}, "SELECT document, signature, told FROM remote_entries WHERE folder = ? ORDER BY sequence", folder)
	if err != nil {
		return remote.Followed{}, err
	}
	leavings, err := collect(ctx, r.db, "read the browsers that left", func(scan func(...any) error) (format.Signed, error) {
		var one format.Signed
		return one, scan((*[]byte)(&one.Document), (*[]byte)(&one.Signature))
	}, "SELECT document, signature FROM remote_leavings WHERE folder = ? ORDER BY device", folder)
	return remote.Followed{Entries: entries, Leavings: leavings}, err
}

// Follow implements remote.Repository.
func (r *Repository) Follow(ctx context.Context, folder string, added []remote.Entry, leavings []format.Signed, listed []format.Hash) error {
	return r.within(ctx, "keep the list of devices", func(tx *sql.Tx) error {
		if err := follow(ctx, tx, folder, added, leavings); err != nil {
			return err
		}
		ids, err := json.Marshal(hexes(listed))
		if err != nil {
			return err
		}
		// What was said to a PC that left is not lost with it: what still
		// waited is set apart, and a press and what was taken are forgotten.
		for _, query := range []string{
			"DELETE FROM remote_wrote WHERE folder = ?1 AND lower(hex(device)) NOT IN (SELECT value FROM json_each(?2)) AND (card <> '' OR state IN ('received', 'taken_back'))",
			"UPDATE remote_wrote SET state = 'undelivered', bot = '' WHERE folder = ?1 AND lower(hex(device)) NOT IN (SELECT value FROM json_each(?2)) AND state = 'waiting'",
		} {
			if _, err := tx.ExecContext(ctx, query, folder, string(ids)); err != nil {
				return err
			}
		}
		for _, table := range []string{"remote_key_documents", "remote_peers"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE folder = ? AND lower(hex(device)) NOT IN (SELECT value FROM json_each(?))", folder, string(ids)); err != nil {
				return err
			}
		}
		return dropWaiting(ctx, tx)
	})
}

func follow(ctx context.Context, tx *sql.Tx, folder string, added []remote.Entry, leavings []format.Signed) error {
	for _, e := range added {
		_, err := tx.ExecContext(ctx, "INSERT INTO remote_entries (folder, sequence, document, signature, told) "+
			"SELECT ?1, coalesce(max(sequence), 0) + 1, ?2, ?3, ?4 FROM remote_entries WHERE folder = ?1",
			folder, []byte(e.Document), []byte(e.Signature), flag(e.Told))
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM remote_leavings WHERE folder = ?", folder); err != nil {
		return err
	}
	for _, one := range leavings {
		var of format.Leaving
		if err := json.Unmarshal(one.Document, &of); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO remote_leavings (folder, device, document, signature) VALUES (?, ?, ?, ?)",
			folder, of.Device[:], []byte(one.Document), []byte(one.Signature)); err != nil {
			return err
		}
	}
	return nil
}

// Told implements remote.Repository.
func (r *Repository) Told(ctx context.Context, folder string, sequence int64) error {
	_, err := r.db.ExecContext(ctx, "UPDATE remote_entries SET told = 1 WHERE folder = ? AND sequence = ?", folder, sequence)
	return errorx.Wrap(err, "keep that a new device was seen")
}

// Documents implements remote.Repository.
func (r *Repository) Documents(ctx context.Context, folder string) ([]remote.Document, error) {
	return collect(ctx, r.db, "read the devices' key documents", func(scan func(...any) error) (remote.Document, error) {
		var d remote.Document
		var device []byte
		err := scan(&device, (*[]byte)(&d.Signed.Document), (*[]byte)(&d.Signed.Signature), &d.Published)
		copy(d.Device[:], device)
		return d, err
	}, "SELECT device, document, signature, published FROM remote_key_documents WHERE folder = ? ORDER BY device", folder)
}

// KeepDocument implements remote.Repository.
func (r *Repository) KeepDocument(ctx context.Context, folder string, d remote.Document) error {
	return errorx.Wrap(keepDocument(ctx, r.db, folder, d), "keep a device's key document")
}

// Receiving implements remote.Repository.
func (r *Repository) Receiving(ctx context.Context, folder string) ([]remote.Receiving, error) {
	return collect(ctx, r.db, "read the numbers of the receiving keys", func(scan func(...any) error) (remote.Receiving, error) {
		var one remote.Receiving
		var made, replaced int64
		err := scan(&one.Number, &made, &replaced)
		one.Made, one.Replaced = at(made), at(replaced)
		return one, err
	}, "SELECT number, made_at, replaced_at FROM remote_receiving_keys WHERE folder = ? ORDER BY number", folder)
}

// AddReceiving implements remote.Repository.
func (r *Repository) AddReceiving(ctx context.Context, folder string, one remote.Receiving) error {
	_, err := r.db.ExecContext(ctx, "INSERT INTO remote_receiving_keys (folder, number, made_at, replaced_at) VALUES (?, ?, ?, ?) "+
		"ON CONFLICT (folder, number) DO UPDATE SET made_at = excluded.made_at", folder, one.Number, millis(one.Made), millis(one.Replaced))
	return errorx.Wrap(err, "keep the number of a receiving key")
}

// Published implements remote.Repository.
func (r *Repository) Published(ctx context.Context, folder string, id format.Hash, number int64, when time.Time) error {
	return r.within(ctx, "keep that a receiving key is given out", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE remote_key_documents SET published = 1 WHERE folder = ? AND device = ?", folder, id[:]); err != nil {
			return err
		}
		// A time that is still to come was written by a clock that was
		// ahead.
		_, err := tx.ExecContext(ctx, "UPDATE remote_receiving_keys SET replaced_at = ?1 WHERE folder = ?2 AND number < ?3 AND (replaced_at = 0 OR replaced_at > ?1)",
			millis(when), folder, number)
		return err
	})
}

// ForgetReceiving implements remote.Repository.
func (r *Repository) ForgetReceiving(ctx context.Context, folder string, number int64) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM remote_receiving_keys WHERE folder = ? AND number = ?", folder, number)
	return errorx.Wrap(err, "forget the number of a receiving key")
}

// execer is the database or a transaction of it.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func keepDocument(ctx context.Context, to execer, folder string, d remote.Document) error {
	_, err := to.ExecContext(ctx, "INSERT INTO remote_key_documents (folder, device, document, signature, published) VALUES (?, ?, ?, ?, ?) "+
		"ON CONFLICT (folder, device) DO UPDATE SET document = excluded.document, signature = excluded.signature, published = excluded.published",
		folder, d.Device[:], []byte(d.Signed.Document), []byte(d.Signed.Signature), flag(d.Published))
	return err
}

// one runs a statement that has to change a row.
func (r *Repository) one(ctx context.Context, to execer, what, query string, args ...any) error {
	done, err := to.ExecContext(ctx, query, args...)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	changed, err := done.RowsAffected()
	if err == nil && changed != 1 {
		err = errorx.New(errorx.KindFailedPrecondition, "the device is no longer being made")
	}
	return errorx.Wrap(err, what)
}

func (r *Repository) within(ctx context.Context, what string, do func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return errorx.Wrap(err, what)
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return errorx.Wrap(err, what)
	}
	return errorx.Wrap(tx.Commit(), what)
}

func collect[T any](ctx context.Context, db *sql.DB, what string, read func(scan func(...any) error) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errorx.Wrap(err, what)
	}
	defer func() { _ = rows.Close() }()
	var all []T
	for rows.Next() {
		one, err := read(rows.Scan)
		if err != nil {
			return nil, errorx.Wrap(err, what)
		}
		all = append(all, one)
	}
	return all, errorx.Wrap(rows.Err(), what)
}

func hexes(ids []format.Hash) []string {
	all := make([]string, len(ids))
	for i, id := range ids {
		all[i] = hex.EncodeToString(id[:])
	}
	return all
}
