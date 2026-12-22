package disk

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/errorx"
)

// Unsent keeps, on this PC, what the person has written of a task or of
// a reply and not sent, apart for each space: the organization's slug,
// empty for the person's own. It is a person's text, so it is sealed
// with the Cowork's other files (ADR-0371), and stays in memory alone
// where they do.
type Unsent struct {
	vault *page.Vault
	mu    sync.Mutex
}

// unsentBlob is the name of the sealed record they are kept in.
const unsentBlob = "unsent"

// Unsent answers what is kept unsent beside this Cowork's pages.
func (s *Store) Unsent() *Unsent { return &Unsent{vault: s.vault} }

// unsent is the record, keyed inside it since a reply's key holds
// spaces and slashes and names no file.
type unsent struct {
	Drafts  map[string]unsentDraft `json:"drafts"`
	Replies map[string]string      `json:"replies"`
}

type unsentDraft struct {
	Space string          `json:"space"`
	Page  string          `json:"page"`
	Draft json.RawMessage `json:"draft"`
}

// inSpace keys what is kept of id in the space, which holds no slash.
func inSpace(space, id string) string { return space + "/" + id }

func (u *Unsent) change(change func(*unsent)) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read()
	if err != nil {
		return err
	}
	change(&all)
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep what is unsent")
	}
	return u.vault.PutBlob(unsentBlob, data)
}

func (u *Unsent) read() (unsent, error) {
	all := unsent{Drafts: map[string]unsentDraft{}, Replies: map[string]string{}}
	data, err := u.vault.Blob(unsentBlob)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return unsent{}, err
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return unsent{}, errorx.Wrap(err, "read what is unsent")
	}
	return all, nil
}

// Drafts answers the tasks being written on the page, whole.
func (u *Unsent) Drafts(space, page string) ([]json.RawMessage, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read()
	if err != nil {
		return nil, err
	}
	out := []json.RawMessage{}
	for _, key := range slices.Sorted(maps.Keys(all.Drafts)) {
		if d := all.Drafts[key]; d.Space == space && d.Page == page {
			out = append(out, d.Draft)
		}
	}
	return out, nil
}

// KeepDraft keeps the task being written as id on the page.
func (u *Unsent) KeepDraft(space, id, page string, draft json.RawMessage) error {
	return u.change(func(all *unsent) {
		all.Drafts[inSpace(space, id)] = unsentDraft{Space: space, Page: page, Draft: draft}
	})
}

// DropDraft forgets the task being written as id.
func (u *Unsent) DropDraft(space, id string) error {
	return u.change(func(all *unsent) { delete(all.Drafts, inSpace(space, id)) })
}

// Reply answers the unsent reply kept under key, empty where none is.
func (u *Unsent) Reply(space, key string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read()
	if err != nil {
		return "", err
	}
	return all.Replies[inSpace(space, key)], nil
}

// KeepReply keeps text as the unsent reply under key.
func (u *Unsent) KeepReply(space, key, text string) error {
	return u.change(func(all *unsent) { all.Replies[inSpace(space, key)] = text })
}

// DropReply forgets the unsent reply under key.
func (u *Unsent) DropReply(space, key string) error {
	return u.change(func(all *unsent) { delete(all.Replies, inSpace(space, key)) })
}

// ForgetOrganizations forgets what is kept of every organization, which
// is the account's, and keeps the person's own space.
func (u *Unsent) ForgetOrganizations() error {
	own := inSpace("", "")
	return u.change(func(all *unsent) {
		maps.DeleteFunc(all.Drafts, func(_ string, d unsentDraft) bool { return d.Space != "" })
		maps.DeleteFunc(all.Replies, func(key, _ string) bool { return !strings.HasPrefix(key, own) })
	})
}
