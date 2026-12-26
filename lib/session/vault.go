package session

import (
	"sync"

	"github.com/garamsh/garam/lib/errorx"
)

// ErrNoValue is what a Vault answers for a name it holds nothing under.
var ErrNoValue = errorx.New(errorx.KindNotFound, "the vault holds no value under the name")

// Vault is where a native client keeps its session and the device key
// the session is bound to, in place of the credentials file
// (garam-server ADR-0370, ADR-0367 decision 4): the client's secret
// store, the OS keychain on a desktop. An implementation keeps a value
// to its owner alone and never falls back to a file.
type Vault interface {
	// Get answers the value held under name, or ErrNoValue.
	Get(name string) ([]byte, error)
	// Set keeps value under name, in place of what name held.
	Set(name string, value []byte) error
	// Delete forgets what name holds; a name holding nothing is no
	// error.
	Delete(name string) error
}

// MemoryVault is a Vault that holds its values in the process alone,
// for a client with no secret store: the session ends with the process
// and the person signs in again at the next start.
type MemoryVault struct {
	mu     sync.Mutex
	values map[string][]byte
}

var _ Vault = (*MemoryVault)(nil)

// NewMemoryVault is an empty MemoryVault.
func NewMemoryVault() *MemoryVault { return &MemoryVault{values: map[string][]byte{}} }

// Get implements Vault.
func (m *MemoryVault) Get(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.values[name]
	if !ok {
		return nil, ErrNoValue
	}
	return append([]byte(nil), value...), nil
}

// Set implements Vault.
func (m *MemoryVault) Set(name string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[name] = append([]byte(nil), value...)
	return nil
}

// Delete implements Vault.
func (m *MemoryVault) Delete(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, name)
	return nil
}
