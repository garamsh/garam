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
	"fmt"
	"io/fs"
	"log/slog"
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
	log  *slog.Logger
}

var _ identity.Store = (*Store)(nil)

type stored struct {
	Binding   *storedBinding `json:"binding,omitempty"`
	Presented string         `json:"presented,omitempty"`
	Claim     storedClaim    `json:"claim,omitzero"`
}

type storedClaim struct {
	Registration string `json:"registration"`
	GRN          string `json:"grn,omitempty"`
	Failure      string `json:"failure,omitempty"`
}

type storedBinding struct {
	GRN       string    `json:"grn"`
	ClientID  string    `json:"clientId"`
	TokenURL  string    `json:"tokenUrl"`
	Key       string    `json:"key"`
	KeySince  time.Time `json:"keySince"`
	Successor string    `json:"successor,omitempty"`
	Refused   bool      `json:"successorRefused,omitempty"`
}

// Open makes dir where it is missing and locks it, so one process
// writes it. It refuses a directory another account may enter, and
// leaves its mode alone. Close releases it.
func Open(dir string, log *slog.Logger) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, wrap(err, "make the state directory")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, wrap(err, "stat the state directory")
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return nil, errorx.New(errorx.KindFailedPrecondition,
			fmt.Sprintf("state directory %s is open to other accounts "+
				"(mode %04o); want 0700", dir, mode))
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
	return &Store{dir: dir, lock: lock, log: log}, nil
}

// Close releases the directory.
func (s *Store) Close() error { return s.lock.Close() }

// Load answers the stored State. It refuses a file another account may
// read or write: its key can no longer be taken as the connector's own.
func (s *Store) Load(context.Context) (identity.State, error) {
	data, found, err := s.ReadFile(stateName)
	if err != nil || !found {
		return identity.State{}, err
	}
	return Unmarshal(data)
}

// ReadFile answers the contents of the named file in the directory, and
// false where it does not exist. It refuses a file another account may
// read or write.
func (s *Store) ReadFile(name string) ([]byte, bool, error) {
	path := filepath.Join(s.dir, name)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, wrap(err, "stat the state file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, false, errorx.New(errorx.KindFailedPrecondition,
			"state file "+path+" is open to other accounts; want 0600")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, wrap(err, "read the state file")
	}
	return data, true, nil
}

// Unmarshal reads a State Marshal wrote.
func Unmarshal(data []byte) (identity.State, error) {
	var err error
	var read stored
	if err = json.Unmarshal(data, &read); err != nil {
		// The decoder's error can quote the file, which holds keys.
		return identity.State{}, corrupt()
	}
	state := identity.State{Presented: read.Presented,
		Claim: identity.Claim(read.Claim)}
	if b := read.Binding; b != nil {
		binding := &identity.Binding{
			Record: identity.Record{
				GRN: b.GRN, ClientID: b.ClientID, TokenURL: b.TokenURL},
			KeySince:         b.KeySince,
			SuccessorRefused: b.Refused,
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

// Save writes the State beside the file and renames it over. Once
// renamed the State is stored: a failure to sync the directory is
// logged, and a power loss may then bring the earlier file back.
func (s *Store) Save(_ context.Context, state identity.State) error {
	data, err := Marshal(state)
	if err != nil {
		return err
	}
	return s.WriteFile(stateName, data)
}

// Marshal encodes a State, its keys included.
func Marshal(state identity.State) (data []byte, err error) {
	out := stored{Presented: state.Presented,
		Claim: storedClaim(state.Claim)}
	if b := state.Binding; b != nil {
		out.Binding = &storedBinding{GRN: b.Record.GRN,
			ClientID: b.Record.ClientID, TokenURL: b.Record.TokenURL,
			KeySince: b.KeySince, Refused: b.SuccessorRefused}
		if out.Binding.Key, err = encodeKey(b.Key); err != nil {
			return nil, err
		}
		if b.Successor != nil {
			if out.Binding.Successor, err = encodeKey(b.Successor); err != nil {
				return nil, err
			}
		}
	}
	data, err = json.Marshal(out)
	if err != nil {
		return nil, wrap(err, "encode the identity")
	}
	return data, nil
}

// WriteFile writes data beside the named file and renames it over, so
// a reader sees the old file or the new and never a part.
func (s *Store) WriteFile(name string, data []byte) (err error) {
	// CreateTemp makes the file 0600.
	temp, err := os.CreateTemp(s.dir, name+".*")
	if err != nil {
		return wrap(err, "create the identity file")
	}
	renamed := false
	defer func() {
		if err != nil && !renamed {
			err = errors.Join(err, os.Remove(temp.Name()))
		}
	}()
	_, err = temp.Write(data)
	if err = errors.Join(err, temp.Sync(), temp.Close()); err != nil {
		return wrap(err, "write the identity file")
	}
	if err := os.Rename(temp.Name(), filepath.Join(s.dir, name)); err != nil {
		return wrap(err, "replace the identity file")
	}
	renamed = true
	if err := syncDir(s.dir); err != nil {
		s.log.Warn("the identity was saved, but its directory was not "+
			"synced", "error", err)
	}
	return nil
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
