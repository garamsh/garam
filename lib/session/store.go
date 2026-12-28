// Package session is a person's session with the platform (ADR-0120):
// the credentials file it is kept in between runs, the lock two
// processes share it under, the device grant or the authorization code
// with PKCE (ADR-0340) that signs a client in, and the refresh that
// keeps the session live. Every call a client
// makes as the person, the garam CLI's commands (ADR-0133) and the
// desktop app's account calls (ADR-0202) alike, presents the bearer
// Session.Bearer answers, so a credential read from anywhere else lands
// there and nowhere else.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// File is the credentials file: per platform endpoint, the session's
// tokens and the organization the CLI's `garam orgs use` saved. The
// tokens are a session's, so the file is its owner's alone and nothing
// prints it.
type File struct {
	Endpoints map[string]*Entry `json:"endpoints"`
}

// Entry is one endpoint's.
type Entry struct {
	AccessToken      string    `json:"accessToken,omitempty"`
	AccessExpiresAt  time.Time `json:"accessExpiresAt,omitzero"`
	RefreshToken     string    `json:"refreshToken,omitempty"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt,omitzero"`
	Org              string    `json:"org,omitempty"`
	// Person is the GRN of who signed in by the browser, so that it is
	// read where the issuer is not reached. A device grant keeps none.
	Person string `json:"person,omitempty"`
	// DeviceKey is the PKCS #8 private key of the P-256 key a native
	// client's session is bound to (ADR-0370): it proves the session's
	// code redemption and each refresh. Only a Vault or an owner's file
	// holds it, and nothing prints it.
	DeviceKey DeviceKey `json:"deviceKey,omitempty"`
	// Ended says that garam refused the refresh token: the session is
	// over, and the person did not end it here. The rest of the entry
	// stays, for who was signed in.
	Ended bool `json:"ended,omitempty"`
}

// DeviceKey is a device key's PKCS #8 bytes. It prints as nothing but
// its redaction, whichever verb a caller formats it with, so a log
// line or an error that carries an Entry never carries the key; JSON
// still holds the bytes, which the vault keeps.
type DeviceKey []byte

const redactedKey = "[redacted device key]"

// String implements fmt.Stringer.
func (DeviceKey) String() string { return redactedKey }

// GoString implements fmt.GoStringer.
func (DeviceKey) GoString() string { return redactedKey }

// Format implements fmt.Formatter, for every verb.
func (DeviceKey) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redactedKey)) }

// SignedIn reports whether the entry holds a session a refresh can
// still renew at now. An entry with no refresh expiry holds one the
// issuer named no lifetime for, which lasts until a refresh is refused.
func (e *Entry) SignedIn(now time.Time) bool {
	return e != nil && !e.Ended && e.RefreshToken != "" && (e.RefreshExpiresAt.IsZero() || now.Before(e.RefreshExpiresAt))
}

// Path is configHome/garam/<elem...>/credentials, or
// ~/.config/garam/<elem...>/credentials where configHome, the caller's
// XDG_CONFIG_HOME, is empty. A relative one is ignored, as the XDG base
// directory specification has it. A client with a file of its own names
// the directories under garam/ it keeps it in.
func Path(configHome string, elem ...string) (string, error) {
	if !filepath.IsAbs(configHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errorx.Wrap(err, "home directory", errorx.KindFailedPrecondition)
		}
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, "garam", filepath.Join(elem...), "credentials"), nil
}

// vaultName is the name a Vault holds the credentials under.
const vaultName = "credentials"

// vaultLock serializes the updates of the Vault-backed Stores in a
// process that name no LockPath.
var vaultLock = make(chan struct{}, 1)

// Store reads and writes the credentials file at its path under an
// exclusive lock on a file beside it, so two processes refreshing at
// once spend the refresh token once: the second reads what the first
// wrote. Where Vault is set the credentials are its value instead, and
// no file is read or written.
type Store struct {
	Path  string
	Vault Vault
	// LockPath, with a Vault, is the file two processes sharing the
	// Vault take an exclusive lock on around an update, so a refresh
	// token is spent once across them as the credentials file's lock
	// has it. Where empty only the process's own updates are
	// serialized.
	LockPath string
}

// Update runs change on the file's contents under the lock and writes
// what it leaves when it answers true.
func (s Store) Update(change func(*File) (bool, error)) error {
	return s.UpdateContext(context.Background(), change)
}

// UpdateContext is Update that stops waiting for the lock where ctx
// ends. Once it has the lock it goes on to the end.
func (s Store) UpdateContext(ctx context.Context, change func(*File) (bool, error)) error {
	if s.Vault != nil {
		return s.updateVault(ctx, change)
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errorx.Wrap(err, "credentials directory")
	}
	unlock, err := lockPath(ctx, s.Path+".lock")
	if err != nil {
		return err
	}
	defer unlock()
	file, err := s.read()
	if err != nil {
		return err
	}
	write, err := change(file)
	if err != nil || !write {
		return err
	}
	return s.write(file)
}

// lockWait is how long a held lock is waited for before it is tried
// again.
const lockWait = 20 * time.Millisecond

// lockPath takes the exclusive lock on the file at path, made 0600 where
// absent, and answers what releases it. It waits for one held until ctx
// ends.
func lockPath(ctx context.Context, path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, errorx.Wrap(err, "credentials lock")
	}
	lock, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, errorx.Wrap(err, "credentials lock")
	}
	for {
		held, err := tryLock(lock)
		if err != nil {
			_ = lock.Close()
			return nil, errorx.Wrap(err, "credentials lock")
		}
		if held {
			return func() { _ = lock.Close() }, nil
		}
		select {
		case <-ctx.Done():
			_ = lock.Close()
			return nil, waited(ctx)
		case <-time.After(lockWait):
		}
	}
}

// waited is a lock that was not had before ctx ended.
func waited(ctx context.Context) error {
	return errorx.Wrap(ctx.Err(), "wait for the credentials lock", errorx.KindUnavailable)
}

// updateVault is Update over the Vault: the file's JSON is the value
// held under vaultName, and a file left holding no endpoint is
// forgotten.
func (s Store) updateVault(ctx context.Context, change func(*File) (bool, error)) error {
	if s.LockPath == "" {
		select {
		case vaultLock <- struct{}{}:
			defer func() { <-vaultLock }()
		case <-ctx.Done():
			return waited(ctx)
		}
	} else {
		unlock, err := lockPath(ctx, s.LockPath)
		if err != nil {
			return err
		}
		defer unlock()
	}
	file := &File{Endpoints: map[string]*Entry{}}
	raw, err := s.Vault.Get(vaultName)
	switch {
	case errors.Is(err, ErrNoValue):
	case err != nil:
		return errorx.Wrap(err, "credentials vault")
	default:
		if err := json.Unmarshal(raw, file); err != nil {
			return errorx.Wrap(err, "credentials vault", errorx.KindFailedPrecondition)
		}
		if file.Endpoints == nil {
			file.Endpoints = map[string]*Entry{}
		}
	}
	write, err := change(file)
	if err != nil || !write {
		return err
	}
	if len(file.Endpoints) == 0 {
		return errorx.Wrap(s.Vault.Delete(vaultName), "credentials vault")
	}
	raw, err = json.Marshal(file)
	if err != nil {
		return errorx.Wrap(err, "credentials vault")
	}
	return errorx.Wrap(s.Vault.Set(vaultName, raw), "credentials vault")
}

// read answers the file's contents, empty where there is no file. A
// file anyone but its owner can read is refused rather than used: the
// tokens in it are a person's sessions.
func (s Store) read() (*File, error) {
	file := &File{Endpoints: map[string]*Entry{}}
	info, err := os.Stat(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return nil, errorx.Wrap(err, "credentials file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, errorx.New(errorx.KindFailedPrecondition, fmt.Sprintf(
			"%s is readable by others; chmod 600 it, or remove it and sign in again", s.Path))
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		return nil, errorx.Wrap(err, "credentials file")
	}
	if err := json.Unmarshal(raw, file); err != nil {
		return nil, errorx.Wrap(err, s.Path, errorx.KindFailedPrecondition)
	}
	if file.Endpoints == nil {
		file.Endpoints = map[string]*Entry{}
	}
	return file, nil
}

// write replaces the file whole, through a file created 0600 beside it,
// so a reader sees the old contents or the new and never a part.
func (s Store) write(file *File) error {
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return errorx.Wrap(err, "credentials file")
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".credentials-*")
	if err != nil {
		return errorx.Wrap(err, "credentials file")
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return errorx.Wrap(err, "credentials file")
	}
	if err := tmp.Close(); err != nil {
		return errorx.Wrap(err, "credentials file")
	}
	if err := os.Rename(tmp.Name(), s.Path); err != nil {
		return errorx.Wrap(err, "credentials file")
	}
	return nil
}
