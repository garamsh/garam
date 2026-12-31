package secretservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/lib/errorx"
)

// A value is a file of its own under the app's data folder, locked with
// DPAPI for the account that wrote it. The Credential Manager is not
// used: it takes 2560 bytes a value, which a sign-in can pass.

// ErrLocked is never answered on Windows, which has no keyring to lock.
var ErrLocked = errorx.New(errorx.KindUnavailable, "the keyring is locked")

// files keeps a write from renaming over a file a read holds open, which
// Windows refuses.
var files sync.Mutex

// Available answers nil: every Windows has DPAPI.
func Available() error { return nil }

// Locked answers false: DPAPI opens with the account's own sign-in.
func Locked() (bool, error) { return false, nil }

// Unlock does nothing, for the reason [Locked] answers false.
func Unlock(context.Context) error { return nil }

// path is the file of ref's value, named by the hash of ref, which a
// reference's own characters need not fit.
func path(ref string) (string, error) {
	data, err := folders.Data(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return "", errorx.Wrap(err, "find the app's data folder")
	}
	name := sha256.Sum256([]byte(ref))
	return filepath.Join(data, "secrets", hex.EncodeToString(name[:])), nil
}

// entropy binds a locked value to its reference, so that one reference's
// file put under another's name does not open.
func entropy(ref string) []byte { return []byte(service + "\x00" + ref) }

// Get reads the value under ref.
func Get(ref string) (string, error) {
	files.Lock()
	defer files.Unlock()
	file, err := path(ref)
	if err != nil {
		return "", err
	}
	locked, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", errorx.Wrap(err, "read the locked value")
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(locked), nil, blob(entropy(ref)), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", errorx.Wrap(ErrUnreadable, "open the locked value ("+err.Error()+")")
	}
	opened := take(out)
	defer clear(opened)
	return string(opened), nil
}

// Set keeps value under ref. An error holds no part of value.
func Set(ref, value string) error {
	files.Lock()
	defer files.Unlock()
	file, err := path(ref)
	if err != nil {
		return err
	}
	plain := []byte(value)
	defer clear(plain)
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(plain), nil, blob(entropy(ref)), 0, nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return errorx.Wrap(err, "lock the value")
	}
	return errorx.Wrap(replace(file, take(out)), "keep the locked value")
}

// replace writes data to file whole or not at all.
func replace(file string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	sweep(file)
	temp, err := os.CreateTemp(filepath.Dir(file), temps(file)+"*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(temp.Name())
		}
	}()
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if err := errors.Join(err, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), file)
}

// Delete forgets what ref holds, and answers ErrNotFound where it held
// nothing.
func Delete(ref string) error {
	files.Lock()
	defer files.Unlock()
	file, err := path(ref)
	if err != nil {
		return err
	}
	sweep(file)
	err = os.Remove(file)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return errorx.Wrap(err, "delete the locked value")
}

// temps is how the name of each file begins that is written to take
// file's place.
func temps(file string) string { return "new-" + filepath.Base(file) + "-" }

// sweep removes what a write of file left behind that ended before its
// rename. A failure leaves it for the next write.
func sweep(file string) {
	left, err := filepath.Glob(filepath.Join(filepath.Dir(file), temps(file)+"*"))
	if err != nil {
		return
	}
	for _, name := range left {
		_ = os.Remove(name)
	}
}

// blob is data as DPAPI takes it, which needs an address even where there
// are no bytes.
func blob(data []byte) *windows.DataBlob {
	if len(data) == 0 {
		return &windows.DataBlob{Data: new(byte)}
	}
	return &windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
}

// take copies what DPAPI answered, overwrites it and frees it.
func take(out windows.DataBlob) []byte {
	held := unsafe.Slice(out.Data, out.Size)
	defer func() {
		clear(held)
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	}()
	return append([]byte{}, held...)
}
