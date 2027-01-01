package disk

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/errorx"
)

// Unsent keeps, on this PC, what the person has written of a task or of
// a reply and not sent, and which tasks of an organization a message of
// a chat was made into (ADR-0377), apart for each space: the
// organization's slug, empty for the person's own. It is a person's, so
// it is sealed with the Cowork's other files (ADR-0371), and refused
// where they are locked.
type Unsent struct {
	vault *page.Vault
	left  *leftAccount
	now   func() time.Time
	mu    sync.Mutex
}

// leftAccount is what was said of the account while the Cowork was
// locked, applied once it opens, so that one account's records are
// never read under another.
type leftAccount struct {
	mu      sync.Mutex
	account string
	forget  bool
	// owed is the account the organizations' record is yet to be kept
	// for, as it could not be read when that was said.
	owed string
}

func (l *leftAccount) owe(account string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.owed = account
}

func (l *leftAccount) owes() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.owed
}

// keep records what was said where vault is locked, and says whether it
// is. It asks under l.mu, so that nothing is recorded after apply ran.
func (l *leftAccount) keep(vault *page.Vault, record func()) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if vault.Locked() == nil {
		return false
	}
	record()
	return true
}

func (l *leftAccount) apply(u *Unsent) error {
	l.mu.Lock()
	forget, account := l.forget, l.account
	l.forget, l.account = false, ""
	l.mu.Unlock()
	if forget {
		if err := u.ForgetOrganizations(); err != nil {
			return err
		}
	}
	if account != "" {
		return u.KeepFor(account)
	}
	return nil
}

// The sealed records they are kept in. The organizations' are the
// account's and have a record of their own, so that one which does not
// open is thrown away without touching the person's own.
const (
	ownBlob  = "unsent"
	orgsBlob = "unsent-organizations"
)

func blobOf(space string) string {
	if space == "" {
		return ownBlob
	}
	return orgsBlob
}

// Unsent answers what is kept unsent beside this Cowork's pages.
func (s *Store) Unsent() *Unsent { return &Unsent{vault: s.vault, left: &s.left, now: s.now} }

// unsent is the record, keyed inside it since a reply's key holds
// spaces and slashes and names no file.
type unsent struct {
	// Account is whose the organizations' records are.
	Account string `json:"account,omitempty"`
	// Cards are the IDs of the pages made from each message, and nothing
	// else of them: a title is read as the card is drawn.
	Cards   map[string][]string    `json:"cards"`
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

func (u *Unsent) change(space string, change func(*unsent)) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read(space)
	if err != nil {
		return err
	}
	change(&all)
	return u.write(blobOf(space), all)
}

func (u *Unsent) write(blob string, all unsent) error {
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep what is unsent")
	}
	return u.vault.PutBlob(blob, data)
}

func nothingUnsent() unsent {
	return unsent{
		Cards: map[string][]string{}, Drafts: map[string]unsentDraft{}, Replies: map[string]string{},
	}
}

// read opens the record the space is kept in. The organizations' is kept
// for the account first, where it could not be when that was said.
func (u *Unsent) read(space string) (unsent, error) {
	if account := u.left.owes(); space != "" && account != "" {
		if err := u.keepOrgsFor(account); err != nil {
			return unsent{}, err
		}
	}
	return u.open(space)
}

func (u *Unsent) open(space string) (unsent, error) {
	all := nothingUnsent()
	data, err := u.vault.Blob(blobOf(space))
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
	all, err := u.read(space)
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
	return u.change(space, func(all *unsent) {
		all.Drafts[inSpace(space, id)] = unsentDraft{Space: space, Page: page, Draft: draft}
	})
}

// DropDraft forgets the task being written as id.
func (u *Unsent) DropDraft(space, id string) error {
	return u.change(space, func(all *unsent) { delete(all.Drafts, inSpace(space, id)) })
}

// Reply answers the unsent reply kept under key, empty where none is.
func (u *Unsent) Reply(space, key string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read(space)
	if err != nil {
		return "", err
	}
	return all.Replies[inSpace(space, key)], nil
}

// KeepReply keeps text as the unsent reply under key.
func (u *Unsent) KeepReply(space, key, text string) error {
	return u.change(space, func(all *unsent) { all.Replies[inSpace(space, key)] = text })
}

// DropReply forgets the unsent reply under key.
func (u *Unsent) DropReply(space, key string) error {
	return u.change(space, func(all *unsent) { delete(all.Replies, inSpace(space, key)) })
}

// Cards answers the pages made from each message of the space's chats,
// by the message's ID.
func (u *Unsent) Cards(space string) (map[string][]string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.read(space)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for key, pages := range all.Cards {
		if message, ok := strings.CutPrefix(key, inSpace(space, "")); ok {
			out[message] = pages
		}
	}
	return out, nil
}

// KeepCard keeps that page was made from the message.
func (u *Unsent) KeepCard(space, message, page string) error {
	return u.change(space, func(all *unsent) {
		key := inSpace(space, message)
		if !slices.Contains(all.Cards[key], page) {
			all.Cards[key] = append(all.Cards[key], page)
		}
	})
}

// KeepFor keeps the organizations' records for account: those another
// account left, as where its session lapsed, are forgotten first, and
// so is a record that is damaged. One that could not be read this time
// stays, and is kept for account before it is read next.
func (u *Unsent) KeepFor(account string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.left.keep(u.vault, func() { u.left.account = account }) {
		return nil
	}
	return errors.Join(u.keepOrgsFor(account), u.keepWritingFor(account))
}

func (u *Unsent) keepOrgsFor(account string) error {
	// Any organization's slug names the one record they share.
	all, err := u.open("any")
	if err != nil && !damaged(err) {
		u.left.owe(account)
		return err
	}
	u.left.owe("")
	others := err != nil || all.Account != "" && all.Account != account
	if err != nil {
		slog.Error("what is unsent of the organizations does not open and is thrown away", "error", err)
	}
	if others {
		all = nothingUnsent()
	}
	all.Account = account
	err = u.write(orgsBlob, all)
	if err != nil && others {
		// Another account's records must not stay to be read.
		err = errors.Join(err, u.vault.RemoveBlob(orgsBlob))
	}
	return err
}

// ForgetOrganizations forgets what is kept of every organization, which
// is the account's, and keeps the person's own space.
func (u *Unsent) ForgetOrganizations() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.left.keep(u.vault, func() { u.left.forget, u.left.account = true, "" }) {
		return nil
	}
	u.left.owe("")
	return errors.Join(u.vault.RemoveBlob(orgsBlob), u.vault.RemoveBlob(orgsWritingBlob))
}
