// Package file keeps the connector's identity in one file only the
// connector's account reads.
package file

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/lib/errorx"
)

const (
	stateName = "identity.json"
	lockName  = "lock"
	keyType   = "PRIVATE KEY"
)

// Store is an identity.Store over a directory it holds alone.
type Store struct {
	dir  string
	lock *os.File
}

var _ identity.Store = (*Store)(nil)

type stored struct {
	Binding   *storedBinding `json:"binding,omitempty"`
	Presented string         `json:"presented,omitempty"`
}

type storedBinding struct {
	GRN       string    `json:"grn"`
	ClientID  string    `json:"clientId"`
	TokenURL  string    `json:"tokenUrl"`
	Key       string    `json:"key"`
	KeySince  time.Time `json:"keySince"`
	Successor string    `json:"successor,omitempty"`
}

// Open makes dir where it is missing, closes it to other accounts and
// locks it, so one process writes it. Close releases it.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, wrap(err, "make the state directory")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, wrap(err, "close the state directory")
	}
	lock, err := os.OpenFile(filepath.Join(dir, lockName),
		os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, wrap(err, "open the state lock")
	}
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		return nil, errors.Join(wrap(err,
			"another process holds the state directory"), lock.Close())
	}
	return &Store{dir: dir, lock: lock}, nil
}

// Close releases the directory.
func (s *Store) Close() error { return s.lock.Close() }

// Load answers the stored State. It refuses a file another account may
// read or write: its key can no longer be taken as the connector's own.
func (s *Store) Load(context.Context) (identity.State, error) {
	path := filepath.Join(s.dir, stateName)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return identity.State{}, nil
	}
	if err != nil {
		return identity.State{}, wrap(err, "stat the identity file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return identity.State{}, errorx.New(errorx.KindFailedPrecondition,
			"identity file "+path+" is open to other accounts; want 0600")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return identity.State{}, wrap(err, "read the identity file")
	}
	var read stored
	if err := json.Unmarshal(data, &read); err != nil {
		// The decoder's error can quote the file, which holds keys.
		return identity.State{}, corrupt()
	}
	state := identity.State{Presented: read.Presented}
	if b := read.Binding; b != nil {
		binding := &identity.Binding{
			Record: identity.Record{
				GRN: b.GRN, ClientID: b.ClientID, TokenURL: b.TokenURL},
			KeySince: b.KeySince,
		}
		if binding.Key, err = decodeKey(b.Key); err != nil {
			return identity.State{}, err
		}
		if b.Successor != "" {
			if binding.Successor, err = decodeKey(b.Successor); err != nil {
				return identity.State{}, err
			}
		}
		if b.GRN == "" || b.ClientID == "" || b.TokenURL == "" {
			return identity.State{}, corrupt()
		}
		state.Binding = binding
	}
	return state, nil
}

// Save writes the State beside the file and renames it over.
func (s *Store) Save(_ context.Context, state identity.State) (err error) {
	out := stored{Presented: state.Presented}
	if b := state.Binding; b != nil {
		out.Binding = &storedBinding{GRN: b.Record.GRN,
			ClientID: b.Record.ClientID, TokenURL: b.Record.TokenURL,
			KeySince: b.KeySince}
		if out.Binding.Key, err = encodeKey(b.Key); err != nil {
			return err
		}
		if b.Successor != nil {
			if out.Binding.Successor, err = encodeKey(b.Successor); err != nil {
				return err
			}
		}
	}
	data, err := json.Marshal(out)
	if err != nil {
		return wrap(err, "encode the identity")
	}
	// CreateTemp makes the file 0600.
	temp, err := os.CreateTemp(s.dir, stateName+".*")
	if err != nil {
		return wrap(err, "create the identity file")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(temp.Name()))
		}
	}()
	_, err = temp.Write(data)
	if err = errors.Join(err, temp.Sync(), temp.Close()); err != nil {
		return wrap(err, "write the identity file")
	}
	if err := os.Rename(temp.Name(), filepath.Join(s.dir, stateName)); err != nil {
		return wrap(err, "replace the identity file")
	}
	return syncDir(s.dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return wrap(err, "open the state directory")
	}
	if err := errors.Join(d.Sync(), d.Close()); err != nil {
		return wrap(err, "sync the state directory")
	}
	return nil
}

func encodeKey(key *rsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", wrap(err, "encode a key")
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: keyType, Bytes: der})), nil
}

func decodeKey(encoded string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(encoded))
	if block == nil || block.Type != keyType {
		return nil, corrupt()
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, corrupt()
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, corrupt()
	}
	return key, nil
}

func corrupt() error {
	return errorx.New(errorx.KindDataLoss, "the identity file is unreadable")
}

func wrap(err error, message string) error {
	return errorx.Wrap(err, message, errorx.KindInternal)
}
