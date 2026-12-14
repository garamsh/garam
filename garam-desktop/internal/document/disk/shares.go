package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// Shares keeps, on this PC, the personal pages shared through a copy on
// the platform (platform ADR-0299): one JSON file of what this PC last
// sent or took in of each, by node ID.
type Shares struct {
	path string
	mu   sync.Mutex
}

// SharesPath is the file the shares are kept in: cowork-shares.json
// beside the personal Cowork's folder, at location.
func SharesPath(location string) string {
	return filepath.Join(filepath.Dir(location), "cowork-shares.json")
}

// OpenShares returns the shares kept at path, a file made at the first
// share.
func OpenShares(path string) *Shares { return &Shares{path: path} }

func (s *Shares) read() (map[string]document.ShareState, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]document.ShareState{}, nil
	}
	if err != nil {
		return nil, errorx.Wrap(err, "read the shared pages")
	}
	all := map[string]document.ShareState{}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, errorx.Wrap(err, "read the shared pages")
	}
	return all, nil
}

// Shared answers every shared page's state, by node ID.
func (s *Shares) Shared(_ context.Context) (map[string]document.ShareState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

// Keep keeps the state of the shared page id.
func (s *Shares) Keep(_ context.Context, id string, state document.ShareState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	all[id] = state
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep the shared pages")
	}
	return atomic(s.path, data)
}

// Forget forgets the page id, which is no longer shared.
func (s *Shares) Forget(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := all[id]; !ok {
		return nil
	}
	delete(all, id)
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep the shared pages")
	}
	return atomic(s.path, data)
}
