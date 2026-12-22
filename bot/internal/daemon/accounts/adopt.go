package accounts

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// Adopt takes over the further Claude accounts of dir, a folder of whole Claude Code folders as a store
// WithClaude keeps them, into a store WithLogins: each one's label, state and place in the order. It
// changes nothing in dir. An account it took over before keeps what the store knows of it, one whose
// sign-in never completed is left out, and one the person removed since stays removed. Each account
// whose folder is in dir is Unmoved until Moved.
func (s *Store) Adopt(dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	const harness = hostworkspace.ClaudeHarness
	before := &Store{claudeDir: dir, now: s.now}
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || id == DefaultID || strings.Contains(id, ".") {
			continue
		}
		m := before.readMeta(harness, id)
		if m.Pending {
			continue
		}
		if _, err := os.Stat(s.metaPath(harness, id)); err == nil {
			m = s.readMeta(harness, id)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		m.Adopted, m.Unmoved = true, true
		if err := s.writeMeta(harness, id, m); err != nil {
			return err
		}
	}
	order := before.readOrder(harness)
	if len(order) == 0 || s.readOrder(harness) != nil {
		return nil
	}
	raw, err := json.Marshal(order)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(harness), 0o700); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(s.Dir(harness), "order"), raw, 0o600)
}

// Unmoved are the ids of the adopted accounts whose earlier folder is not known to be set aside, a
// removed one's among them, since its folder holds what its Bots left too.
func (s *Store) Unmoved() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.furtherIDs(hostworkspace.ClaudeHarness)
	if err != nil {
		return nil, err
	}
	var unmoved []string
	for _, id := range ids {
		if s.readMeta(hostworkspace.ClaudeHarness, id).Unmoved {
			unmoved = append(unmoved, id)
		}
	}

	return unmoved, nil
}

// Moved records that the earlier folder of the account is set aside.
func (s *Store) Moved(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.readMeta(hostworkspace.ClaudeHarness, id)
	m.Unmoved = false

	return s.writeMeta(hostworkspace.ClaudeHarness, id, m)
}
