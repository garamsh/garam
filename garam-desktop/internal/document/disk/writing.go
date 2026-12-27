package disk

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/lib/errorx"
)

// The writing on a page that its store has not taken is kept through a
// killed app and a power cut (ADR-0440), sealed as the rest of Unsent
// is, in records of its own: it is written as the person types.
const (
	ownWritingBlob  = "writing"
	orgsWritingBlob = "writing-organizations"

	writingFormat = 1
	writingKept   = 7 * 24 * time.Hour
	// writingLimit is the most one record holds, and writingAllLimit
	// all of them together.
	writingLimit    = 1 << 20
	writingAllLimit = 10 * writingLimit
	// confirmAfter is how far apart two refusals of a page are for the
	// second to delete what is kept of it.
	confirmAfter = time.Minute
)

type writingRecord struct {
	Space   string          `json:"space"`
	Page    string          `json:"page"`
	Version int             `json:"version"`
	At      int64           `json:"at"`
	Format  int             `json:"format"`
	Draft   json.RawMessage `json:"draft"`
}

type writings struct {
	// Account is whose the organizations' records are.
	Account string                   `json:"account,omitempty"`
	Records map[string]writingRecord `json:"records"`
	// Refused is when each page was first refused, by space and page.
	Refused map[string]int64 `json:"refused"`
}

func writingBlobOf(space string) string {
	if space == "" {
		return ownWritingBlob
	}
	return orgsWritingBlob
}

// damaged says whether err is of a file that will never open, as
// against one that could not be read this time.
func damaged(err error) bool {
	var syntax *json.SyntaxError
	var mistyped *json.UnmarshalTypeError
	return errors.Is(err, page.ErrSealed) || errors.As(err, &syntax) || errors.As(err, &mistyped)
}

// readWriting opens the records of a blob, without the records and the
// refusals past seven days. A damaged blob is thrown away; any other
// failure to read leaves it.
func (u *Unsent) readWriting(blob string) (writings, error) {
	all := writings{Records: map[string]writingRecord{}, Refused: map[string]int64{}}
	if err := u.vault.Locked(); err != nil {
		return all, err
	}
	data, err := u.vault.Blob(blob)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	var read writings
	if err == nil {
		err = json.Unmarshal(data, &read)
	}
	if err != nil && !damaged(err) {
		return all, errorx.Wrap(err, "read unsaved writing")
	}
	if err != nil {
		slog.Error("unsaved writing does not open and is thrown away", "error", err)
		return all, u.vault.RemoveBlob(blob)
	}
	all.Account = read.Account
	since := u.now().Add(-writingKept).UnixMilli()
	for key, r := range read.Records {
		if r.At >= since {
			all.Records[key] = r
		}
	}
	for key, at := range read.Refused {
		if at >= since {
			all.Refused[key] = at
		}
	}
	return all, nil
}

func (u *Unsent) writeWriting(blob string, all writings) error {
	data, err := json.Marshal(all)
	if err != nil {
		return errorx.Wrap(err, "keep unsaved writing")
	}
	return u.vault.PutBlob(blob, data)
}

// keepWritingFor keeps the organizations' writing for account, under
// u.mu: another account's is forgotten, whether or not the person's own
// space can be read. What is past its seven days goes from both
// records.
func (u *Unsent) keepWritingFor(account string) error {
	return errors.Join(u.keepOwnWriting(), u.keepOrgsWriting(account))
}

func (u *Unsent) keepOwnWriting() error {
	own, err := u.readWriting(ownWritingBlob)
	if err != nil {
		return err
	}
	return u.writeWriting(ownWritingBlob, own)
}

func (u *Unsent) keepOrgsWriting(account string) error {
	all, err := u.readWriting(orgsWritingBlob)
	if err != nil {
		return err
	}
	others := all.Account != account
	if others {
		all = writings{Account: account}
	}
	err = u.writeWriting(orgsWritingBlob, all)
	if err != nil && others {
		// Another account's records must not stay to be read.
		return errors.Join(err, u.vault.RemoveBlob(orgsWritingBlob))
	}
	return err
}

// KeepWriting keeps the record of a page in the space, over what it
// held under that ID. An organization's is kept for the account signed
// in alone: after sign-out, and for another account, nothing is
// written.
func (u *Unsent) KeepWriting(space, account string, w document.Writing) (document.Keeping, error) {
	if len(w.Draft) > writingLimit {
		return document.Full, nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	blob, other := writingBlobOf(space), ownWritingBlob
	if space == "" {
		other = orgsWritingBlob
	}
	all, err := u.readWriting(blob)
	if err != nil {
		return document.KeptNot, err
	}
	if space != "" && (account == "" || all.Account != account) {
		return document.KeptNot, nil
	}
	rest, err := u.readWriting(other)
	if err != nil {
		return document.KeptNot, err
	}
	key := inSpace(space, w.ID)
	size := len(w.Draft)
	for _, records := range []map[string]writingRecord{all.Records, rest.Records} {
		for k, r := range records {
			if k != key {
				size += len(r.Draft)
			}
		}
	}
	if size > writingAllLimit {
		return document.Full, nil
	}
	all.Records[key] = writingRecord{
		Space: space, Page: w.Page, Version: w.Version,
		At: u.now().UnixMilli(), Format: writingFormat, Draft: w.Draft,
	}
	if err := u.writeWriting(blob, all); errors.Is(err, syscall.ENOSPC) {
		return document.Full, nil
	} else if err != nil {
		return document.KeptNot, err
	}
	return document.Kept, nil
}

// changeWriting applies change to the space's records where account may
// reach them.
func (u *Unsent) changeWriting(space, account string, change func(*writings)) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.readWriting(writingBlobOf(space))
	if err != nil {
		return err
	}
	if space != "" && (account == "" || all.Account != account) {
		return nil
	}
	change(&all)
	return u.writeWriting(writingBlobOf(space), all)
}

// DropWriting forgets the record.
func (u *Unsent) DropWriting(space, account, id string) error {
	return u.changeWriting(space, account, func(all *writings) {
		delete(all.Records, inSpace(space, id))
	})
}

// shownWriting answers the records of the space that may be shown, by
// their keys, the oldest change first: none of a page whose refusal
// waits to be confirmed.
func (u *Unsent) shownWriting(space, account string) ([]string, writings, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	all, err := u.readWriting(writingBlobOf(space))
	if err != nil || space != "" && (account == "" || all.Account != account) {
		return nil, all, err
	}
	var keys []string
	for key, r := range all.Records {
		_, barred := all.Refused[inSpace(space, r.Page)]
		if r.Space == space && r.Format == writingFormat && !barred {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(all.Records[a].At, all.Records[b].At), strings.Compare(a, b))
	})
	return keys, all, nil
}

// Writings answers the records of the page, oldest first.
func (u *Unsent) Writings(space, account, page string) ([]document.Writing, error) {
	keys, all, err := u.shownWriting(space, account)
	out := []document.Writing{}
	for _, key := range keys {
		if r := all.Records[key]; r.Page == page {
			id := strings.TrimPrefix(key, inSpace(space, ""))
			out = append(out, document.Writing{ID: id, Page: r.Page, Version: r.Version, Draft: r.Draft})
		}
	}
	return out, err
}

// WritingPages answers the pages of the space with unsaved writing, the
// last changed first.
func (u *Unsent) WritingPages(space, account string) ([]document.WritingPage, error) {
	keys, all, err := u.shownWriting(space, account)
	out := []document.WritingPage{}
	seen := map[string]bool{}
	for _, key := range slices.Backward(keys) {
		if r := all.Records[key]; !seen[r.Page] {
			seen[r.Page] = true
			out = append(out, document.WritingPage{Page: r.Page, At: r.At})
		}
	}
	return out, err
}

func dropWritingOf(all *writings, space, page string) {
	for key, r := range all.Records {
		if r.Space == space && r.Page == page {
			delete(all.Records, key)
		}
	}
}

// DiscardWriting forgets all that is kept of the page.
func (u *Unsent) DiscardWriting(space, account, page string) error {
	return u.changeWriting(space, account, func(all *writings) { dropWritingOf(all, space, page) })
}

// WritingAccess is told whether the page is the person's to write. What
// is kept of one refused twice, a minute or more apart, is deleted, and
// the answer says where this call did that.
func (u *Unsent) WritingAccess(space, account, page string, writes bool) (bool, error) {
	deleted := false
	err := u.changeWriting(space, account, func(all *writings) {
		deleted = false
		key := inSpace(space, page)
		first, refused := all.Refused[key]
		switch {
		case writes:
			delete(all.Refused, key)
		case !refused:
			all.Refused[key] = u.now().UnixMilli()
		case u.now().Sub(time.UnixMilli(first)) >= confirmAfter:
			dropWritingOf(all, space, page)
			delete(all.Refused, key)
			deleted = true
		}
	})
	return deleted && err == nil, err
}
