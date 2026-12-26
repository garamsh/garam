package disk

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/errorx"
)

// Shares keeps, on this PC, the personal pages shared through a copy on
// the platform (platform ADR-0299): what this PC last sent or took in of
// each, by node ID. What it holds is a page's name and body, so it is
// sealed with the Cowork's other files (ADR-0371).
type Shares struct {
	vault *page.Vault
	mu    sync.Mutex
}

// sharesBlob is the name of the sealed record the shares are kept in.
const sharesBlob = "shares"

// Shares answers the shares kept beside this Cowork's pages.
func (s *Store) Shares() *Shares { return &Shares{vault: s.vault} }

func (s *Shares) read() (map[string]document.ShareState, error) {
	data, err := s.vault.Blob(sharesBlob)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]document.ShareState{}, nil
	}
	if err != nil {
		return nil, err
	}
	all := map[string]document.ShareState{}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, errorx.Wrap(err, "read the shared pages")
	}
	return all, nil
}

func (s *Shares) write(all map[string]document.ShareState) error {
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep the shared pages")
	}
	return s.vault.PutBlob(sharesBlob, data)
}

// Shared answers every shared page's state, by node ID, and none while
// the Cowork is locked, when nothing of a shared page is brought in
// step.
func (s *Shares) Shared(_ context.Context) (map[string]document.ShareState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vault.Locked() != nil {
		return map[string]document.ShareState{}, nil
	}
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
	return s.write(all)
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
	return s.write(all)
}
