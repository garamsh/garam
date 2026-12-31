package page

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// KeyRef is the keychain reference the space key is kept under.
const KeyRef = "cowork-space-key/1"

// CodeLocked is the code of ErrLocked.
const CodeLocked = "cowork.locked"

// ErrLocked refuses the Cowork of a PC whose keychain gives no key:
// nothing is read from it or written to it until the keychain answers
// (ADR-0385). A bot is answered these words.
var ErrLocked = errorx.NewWithCode(errorx.KindUnavailable, CodeLocked,
	"the keyring of this PC gives no key, so the personal Cowork takes no writing until its owner unlocks the keyring",
	nil)

// ErrKeyLost is the reason a Cowork that holds sealed files and finds no
// key in the keychain is not opened: a new key would orphan them.
var ErrKeyLost = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.key_lost",
	"the keychain no longer holds this Cowork's key, so its files stay sealed", nil)

// ErrKeyUnreadable is the reason a Cowork whose key is kept and cannot
// be opened is shut. Nothing is written over the key.
var ErrKeyUnreadable = errorx.NewWithCode(errorx.KindFailedPrecondition, "cowork.key_unreadable",
	"this Cowork's key cannot be read, so its files stay sealed", nil)

// IsLocked says whether err refuses a Cowork for want of its key.
func IsLocked(err error) bool {
	return errors.Is(err, ErrLocked) || errors.Is(err, ErrKeyLost) || errors.Is(err, ErrKeyUnreadable)
}

// Vault keeps sealed pages, versions, files and logs by page ID.
type Vault struct {
	ring  secret.Keyring
	files dirBackend
	// key is nil while the Vault is locked, and why then says for which
	// refusal. Once set it is never taken away.
	key atomic.Pointer[sealer]
	why atomic.Pointer[error]
	// Fault, where set, is asked before each write and removal of a file
	// and refuses it with its error: a test's way to stop a run partway.
	Fault func(op, name string) error
	// mu serializes Unlock.
	mu sync.Mutex
}

// Open opens the sealed files in root under the space key the keychain
// keeps, making the key where there is neither a key nor a file. Where
// the keychain does not answer, or answers without the key of files
// that exist, the Vault is locked: every read and write is refused with
// Locked, and the files are left as they are (ADR-0385).
func Open(ctx context.Context, root string, ring secret.Keyring) (*Vault, error) {
	if err := os.MkdirAll(root, dirMode); err != nil {
		return nil, errorx.Wrap(err, "create the Cowork folder")
	}
	if err := os.Chmod(root, dirMode); err != nil {
		return nil, errorx.Wrap(err, "make the Cowork folder private")
	}
	v := &Vault{ring: ring, files: dirBackend{root: root}}
	key, err := spaceKey(ctx, ring, v.files)
	if err != nil {
		v.refuse(ctx, err)
		return v, nil
	}
	v.key.Store(&sealer{version: KeyVersion, key: key})
	return v, nil
}

// refuse locks the Vault for reason.
func (v *Vault) refuse(ctx context.Context, reason error) {
	slog.WarnContext(ctx, "the personal Cowork is locked", "reason", reason)
	why := error(ErrLocked)
	switch {
	case errors.Is(reason, ErrKeyLost):
		why = ErrKeyLost
	case errors.Is(reason, secret.ErrUnreadable):
		why = ErrKeyUnreadable
	}
	v.why.Store(&why)
}

// Locked is nil where the Vault is open, and otherwise ErrLocked or
// ErrKeyLost.
func (v *Vault) Locked() error {
	if v.key.Load() != nil {
		return nil
	}
	return *v.why.Load()
}

// Unlock asks the keychain for the key again. Where it answers, prepare
// is given the files opened under it, and the Vault is open once that
// succeeds. An open Vault is left as it is.
func (v *Vault) Unlock(ctx context.Context, prepare func(opened *Vault) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key.Load() != nil {
		return nil
	}
	key, err := spaceKey(ctx, v.ring, v.files)
	if err != nil {
		v.refuse(ctx, err)
		return v.Locked()
	}
	s := &sealer{version: KeyVersion, key: key}
	opened := &Vault{ring: v.ring, files: v.files, Fault: v.Fault}
	opened.key.Store(s)
	if err := prepare(opened); err != nil {
		return err
	}
	v.key.Store(s)
	return nil
}

// sealing is the key the files are sealed and opened under.
func (v *Vault) sealing() (sealer, error) {
	s := v.key.Load()
	if s == nil {
		return sealer{}, v.Locked()
	}
	return *s, nil
}

// names lists the files held, sorted.
func (v *Vault) names() ([]string, error) {
	if err := v.Locked(); err != nil {
		return nil, err
	}
	return v.files.names()
}

// read answers a file's sealed bytes.
func (v *Vault) read(name string) ([]byte, error) {
	if err := v.Locked(); err != nil {
		return nil, err
	}
	return v.files.read(name)
}

// write keeps sealed bytes under name.
func (v *Vault) write(name string, data []byte) error {
	if err := v.Locked(); err != nil {
		return err
	}
	return v.files.write(name, data)
}

// spaceKey reads the space key from the keychain, or makes and keeps
// it where nothing is sealed yet. A non-nil error is why no key may be
// used for the disk.
func spaceKey(ctx context.Context, ring secret.Keyring, disk dirBackend) ([]byte, error) {
	if err := ring.Available(ctx); err != nil {
		return nil, err
	}
	value, err := ring.Get(ctx, KeyRef)
	switch {
	case err == nil:
		key, derr := hex.DecodeString(string(value))
		if derr != nil || len(key) != keyBytes {
			return nil, ErrKeyLost
		}
		return key, nil
	case !errors.Is(err, secret.ErrValueGone):
		return nil, err
	}
	names, err := disk.names()
	if err != nil {
		return nil, err
	}
	if len(names) > 0 {
		return nil, ErrKeyLost
	}
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	if err := ring.Set(ctx, KeyRef, secret.Value(hex.EncodeToString(key))); err != nil {
		return nil, err
	}
	return key, nil
}

// Names of a page's files.
func pageName(id string) string           { return id + ext }
func versionName(id string, n int) string { return id + ".v" + strconv.Itoa(n) + ext }
func fileName(id string) string           { return id + ".file" + ext }
func logName(id string) string            { return id + ".log" + ext }
func commentsName(id string) string       { return id + ".comments" + ext }

func (v *Vault) put(name, id, column string, number int, plain []byte) error {
	key, err := v.sealing()
	if err != nil {
		return err
	}
	sealed, err := key.seal(id, column, number, plain)
	if err != nil {
		return err
	}
	if v.Fault != nil {
		if err := v.Fault("write", name); err != nil {
			return err
		}
	}
	return v.write(name, sealed)
}

func (v *Vault) removeFile(name string) error {
	if err := v.Locked(); err != nil {
		return err
	}
	if v.Fault != nil {
		if err := v.Fault("remove", name); err != nil {
			return err
		}
	}
	return v.files.remove(name)
}

// get opens a file: fs.ErrNotExist where there is none.
func (v *Vault) get(name, id, column string, number int) ([]byte, error) {
	key, err := v.sealing()
	if err != nil {
		return nil, err
	}
	data, err := v.read(name)
	if err != nil {
		return nil, err
	}
	return key.open(id, column, number, data)
}

// Put seals the page into its file.
func (v *Vault) Put(p Page) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return errorx.Wrap(err, "encode a page")
	}
	return v.put(pageName(p.ID), p.ID, "page", 0, raw)
}

// Get opens the page id: fs.ErrNotExist where there is none.
func (v *Vault) Get(id string) (Page, error) {
	raw, err := v.get(pageName(id), id, "page", 0)
	if err != nil {
		return Page{}, err
	}
	var p Page
	if err := json.Unmarshal(raw, &p); err != nil {
		return Page{}, errorx.Wrap(err, "decode a page")
	}
	return p, nil
}

// All opens every page. A file that does not open is skipped and
// logged, and all of them come back as the one error beside the pages
// that did open, so one corrupt file does not stop the Cowork.
func (v *Vault) All() ([]Page, error) {
	names, err := v.names()
	if err != nil {
		return nil, err
	}
	var out []Page
	var bad []error
	for _, n := range names {
		id, ok := strings.CutSuffix(n, ext)
		if !ok || strings.Contains(id, ".") {
			continue
		}
		p, err := v.Get(id)
		if err != nil {
			slog.Warn("a Cowork file does not open and is skipped", "file", n, "error", err)
			bad = append(bad, errorx.Wrap(err, "open the Cowork file "+n))
			continue
		}
		out = append(out, p)
	}
	return out, errors.Join(bad...)
}

// PutVersion seals a version of a page.
func (v *Vault) PutVersion(ver Version) error {
	raw, err := json.Marshal(ver)
	if err != nil {
		return errorx.Wrap(err, "encode a version")
	}
	return v.put(versionName(ver.ID, ver.Version), ver.ID, "version", ver.Version, raw)
}

// Version opens version n of the page id: fs.ErrNotExist where none.
func (v *Vault) Version(id string, n int) (Version, error) {
	raw, err := v.get(versionName(id, n), id, "version", n)
	if err != nil {
		return Version{}, err
	}
	var ver Version
	if err := json.Unmarshal(raw, &ver); err != nil {
		return Version{}, errorx.Wrap(err, "decode a version")
	}
	return ver, nil
}

// Versions are the numbers of the versions kept of the page id, rising.
func (v *Vault) Versions(id string) ([]int, error) {
	names, err := v.names()
	if err != nil {
		return nil, err
	}
	var out []int
	prefix := id + ".v"
	for _, n := range names {
		if rest, ok := strings.CutPrefix(n, prefix); ok {
			if num, err := strconv.Atoi(strings.TrimSuffix(rest, ext)); err == nil {
				out = append(out, num)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

// PutFile seals a file page's bytes.
func (v *Vault) PutFile(id string, data []byte) error {
	return v.put(fileName(id), id, "file", 0, data)
}

// File opens a file page's bytes: fs.ErrNotExist where it has none.
func (v *Vault) File(id string) ([]byte, error) { return v.get(fileName(id), id, "file", 0) }

// PutLog seals a chat room's log.
func (v *Vault) PutLog(id string, data []byte) error {
	return v.put(logName(id), id, "log", 0, data)
}

// Log opens a chat room's log: fs.ErrNotExist where it has none.
func (v *Vault) Log(id string) ([]byte, error) { return v.get(logName(id), id, "log", 0) }

// PutComments seals what was said about a page.
func (v *Vault) PutComments(id string, data []byte) error {
	return v.put(commentsName(id), id, "comments", 0, data)
}

// Comments opens what was said about a page: fs.ErrNotExist where
// nothing was.
func (v *Vault) Comments(id string) ([]byte, error) {
	return v.get(commentsName(id), id, "comments", 0)
}

// asideExt ends the name of a file of comments set aside.
const asideExt = ".damaged"

// SetCommentsAside renames the page's comments, as they are, to a name
// nothing opens, removed only with the page.
func (v *Vault) SetCommentsAside(id, stamp string) error {
	name := commentsName(id)
	data, err := v.read(name)
	if err != nil {
		return err
	}
	if err := v.write(name+"."+stamp+asideExt, data); err != nil {
		return err
	}
	return v.removeFile(name)
}

// SetBlobAside renames the record name, as it is, to a name nothing
// opens.
func (v *Vault) SetBlobAside(name, stamp string) error {
	file := name + ".blob" + ext
	data, err := v.read(file)
	if err != nil {
		return err
	}
	if err := v.write(file+"."+stamp+asideExt, data); err != nil {
		return err
	}
	return v.removeFile(file)
}

// Remove deletes every file of the page id: its page, versions, file,
// log and comments, and no file of another ID.
func (v *Vault) Remove(id string) error {
	names, err := v.names()
	if err != nil {
		return err
	}
	for _, n := range names {
		if !ownedBy(id, n) {
			continue
		}
		if err := v.removeFile(n); err != nil {
			return err
		}
	}
	return nil
}

// ownedBy says whether the file name is one of the page id's: the page,
// a version "<id>.v<n>.cw", its file, its log, its comments or comments
// of it set aside.
func ownedBy(id, name string) bool {
	switch name {
	case pageName(id), fileName(id), logName(id), commentsName(id):
		return true
	}
	if strings.HasPrefix(name, commentsName(id)+".") && strings.HasSuffix(name, asideExt) {
		return true
	}
	if owner, _, ok := PieceOf(name); ok {
		return owner == id
	}
	rest, ok := strings.CutPrefix(name, id+".v")
	if !ok {
		return false
	}
	num, ok := strings.CutSuffix(rest, ext)
	if !ok {
		return false
	}
	_, err := strconv.Atoi(num)
	return err == nil
}

// Exists says whether the page id has a file.
func (v *Vault) Exists(id string) (bool, error) {
	_, err := v.read(pageName(id))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Blobs answers the names of the records that begin with prefix, sorted.
func (v *Vault) Blobs(prefix string) ([]string, error) {
	names, err := v.names()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if name, ok := strings.CutSuffix(n, ".blob"+ext); ok && strings.HasPrefix(name, prefix) {
			out = append(out, name)
		}
	}
	return out, nil
}

// PutBlob seals a named record that belongs to no page, such as the
// shared pages' state.
func (v *Vault) PutBlob(name string, data []byte) error {
	return v.put(name+".blob"+ext, name, "blob", 0, data)
}

// RemoveBlob forgets a named record, without opening it.
func (v *Vault) RemoveBlob(name string) error { return v.removeFile(name + ".blob" + ext) }

// Blob opens a named record: fs.ErrNotExist where there is none.
func (v *Vault) Blob(name string) ([]byte, error) {
	return v.get(name+".blob"+ext, name, "blob", 0)
}
