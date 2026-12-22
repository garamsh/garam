package accounts

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// Adopt takes over the further Claude accounts of dir, a folder of whole Claude Code folders as a store
// WithClaude keeps them, into a store WithLogins: each one's label, state and place in the order. It
// changes nothing in dir. An account it took over before keeps what the store knows of it, one whose
// sign-in never completed is left out, and one the person removed since stays removed. Each account
// whose folder is in dir is Unmoved until Moved. A folder whose name is no login folder's gives its
// account a new id, and its name as the label where it had none.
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
	renamed := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || name == DefaultID || strings.Contains(name, ".") {
			continue
		}
		m := before.readMeta(harness, name)
		if m.Pending {
			continue
		}
		id := name
		if !hostworkspace.ValidAccount(name) {
			if id = s.adoptedAs(harness, name); id == "" {
				if id, err = newID(); err != nil {
					return err
				}
			}
			m.Folder = name
			if m.Label == "" {
				m.Label = name[:min(len(name), maxLabel)]
			}
			renamed[name] = id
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
	for i, name := range order {
		if id, ok := renamed[name]; ok {
			order[i] = id
		}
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

// adoptedAs is the id of the account whose earlier folder had a name that is no account's, empty where
// there is none. s.mu is held.
func (s *Store) adoptedAs(harness, folder string) string {
	if !s.LoginFolders() || folder == "" {
		return ""
	}
	ids, err := s.furtherIDs(harness)
	if err != nil {
		return ""
	}
	i := slices.IndexFunc(ids, func(id string) bool { return s.readMeta(harness, id).Folder == folder })
	if i < 0 {
		return ""
	}

	return ids[i]
}

// Unmoved are the adopted accounts whose earlier folder is not known to be set aside, each with that
// folder's name, a removed one's among them, since its folder holds what its Bots left too.
func (s *Store) Unmoved() (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.furtherIDs(hostworkspace.ClaudeHarness)
	if err != nil {
		return nil, err
	}
	unmoved := map[string]string{}
	for _, id := range ids {
		if m := s.readMeta(hostworkspace.ClaudeHarness, id); m.Unmoved {
			unmoved[id] = cmp.Or(m.Folder, id)
		}
	}

	return unmoved, nil
}

// DropRemoved takes the login that setting its earlier folder aside brought back to an account the
// person removed meanwhile out of use, as Remove does. It does nothing for any other account.
func (s *Store) DropRemoved(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.readMeta(hostworkspace.ClaudeHarness, id)
	if !m.Removed {
		return nil
	}

	return s.dropFolder(hostworkspace.ClaudeHarness, id, m)
}

// Moved records that the earlier folder of the account is set aside.
func (s *Store) Moved(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.readMeta(hostworkspace.ClaudeHarness, id)
	m.Unmoved = false

	return s.writeMeta(hostworkspace.ClaudeHarness, id, m)
}
