package disk

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

// Declare gives the drawer id a text field of its own named name, as one
// made before a task's moves took the name.
func (s *Store) Declare(t *testing.T, id, name string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pages[id]
	sheet := cowork.NewSheet()
	sheet.Properties = []cowork.Definition{{ID: cowork.PropertyID(cowork.NewID()), Name: name, Kind: cowork.KindText}}
	p.Sheet = &sheet
	require.NoError(t, s.seal(p))
}

// Unset takes a value off the page id, as one written before it was
// kept.
func (s *Store) Unset(t *testing.T, id string, property cowork.PropertyID) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pages[id]
	values := maps.Clone(p.Properties)
	if values == nil {
		values = map[cowork.PropertyID]json.RawMessage{}
	}
	delete(values, property)
	p.Properties = values
	require.NoError(t, s.seal(p))
}

// AsEarlierVersion leaves the store listing no page it writes, as one of
// an earlier version does.
func (s *Store) AsEarlierVersion() { s.personal = nil }

// StopList refuses every write of the list of the pages moved.
func (s *Store) StopList() {
	s.vault.Fault = func(_, file string) error {
		if strings.HasPrefix(file, "tasks-moved.") {
			return errors.New("stopped")
		}
		return nil
	}
}
