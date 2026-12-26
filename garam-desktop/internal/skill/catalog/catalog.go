// Package catalog reads garam's list of public skills (ADR-0431
// decision 6) and keeps the last one read in a file, so that it is
// shown without a network. An entry whose text does not match its hash
// or the rules of a skill's text is left out, and a list published
// before the one held is not taken.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

// Path is where the list is, under the release storage's address.
const Path = "/skills/v1/catalog.json"

const (
	// format is the one format of the list this app reads.
	format = 1
	// maxBytes is the most bytes the list holds.
	maxBytes = 4 << 20
	// maxKept is the most bytes of the file of the last list: the list
	// and when it was read.
	maxKept = maxBytes + 1<<10
	// readWait is how long a read of the list takes at most.
	readWait = 20 * time.Second
	// fresh is how old a read is at most where a screen is opened and
	// asks for no other.
	fresh = 5 * time.Minute
	// trusted is how old a read is at most where a skill is added from
	// it.
	trusted = 24 * time.Hour
)

var (
	idForm     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	commitForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Words is what garam writes of a skill, in both languages of the app.
type Words struct {
	Ko string `json:"ko"`
	En string `json:"en"`
}

// Source is where a skill's text is taken from.
type Source struct {
	Author     string `json:"author"`
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Commit     string `json:"commit"`
}

// License is the licence a text is given on under, in full.
type License struct {
	SPDX string `json:"spdx"`
	Text string `json:"text"`
}

// Item is one skill of the list.
type Item struct {
	ID         string   `json:"id"`
	Version    int      `json:"version"`
	Name       Words    `json:"name"`
	Summary    Words    `json:"summary"`
	Categories []string `json:"categories"`
	Body       string   `json:"body"`
	SHA256     string   `json:"sha256"`
	// Left counts the files of the source's folder that are not taken.
	Left    int     `json:"left"`
	Source  Source  `json:"source"`
	License License `json:"license"`
}

// State says what can be done with the list.
type State string

// The states of a List.
const (
	// Current is a list a skill can be added from.
	Current State = "current"
	// Old is a list read longer ago than trusted, or none at all: it is
	// shown, and nothing is added from it.
	Old State = "old"
	// Unreadable is a list of a format this app does not read: the app
	// is to be updated.
	Unreadable State = "unreadable"
)

// List is the list as it was last read.
type List struct {
	Items []Item
	// ReadAt is when it was read, and zero where it never was.
	ReadAt time.Time
	State  State
}

var (
	// ErrOld is an addition from a list that is not Current.
	ErrOld = errorx.NewWithCode(errorx.KindFailedPrecondition, "skill.listOld",
		"the list is to be read again before a skill is added from it", nil)
	// ErrNotListed is a skill the list does not hold.
	ErrNotListed = errorx.NewWithCode(errorx.KindNotFound, "skill.notListed",
		"the skill is not in the list", nil)

	errRead   = errorx.New(errorx.KindUnavailable, "the list of public skills was not read")
	errFormat = errorx.New(errorx.KindFailedPrecondition, "the list of public skills is of a later format")
	errBehind = errorx.New(errorx.KindUnavailable, "the list of public skills that was read is older than the one held")
)

// Catalog is the public list, as this PC holds it.
type Catalog struct {
	address string
	file    string
	client  *http.Client
	now     func() time.Time

	// reading lets one read of the address happen at a time.
	reading sync.Mutex

	mu    sync.Mutex
	items []Item
	// sequence is the held list's, and zero where it names none.
	sequence   int64
	readAt     time.Time
	tried      time.Time
	unreadable bool
}

// kept is the file of the last list read.
type kept struct {
	ReadAt time.Time       `json:"readAt"`
	List   json.RawMessage `json:"list"`
}

// New returns the list under releases, the release storage's address,
// with what file keeps of an earlier read. transport carries the
// requests; nil is http.DefaultTransport. now is the clock.
func New(releases, file string, transport http.RoundTripper, now func() time.Time) *Catalog {
	c := &Catalog{
		address: strings.TrimRight(releases, "/") + Path,
		file:    file,
		client: &http.Client{
			Transport: transport,
			// The list is where it is published and nowhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: now,
	}
	c.load()
	return c
}

// load takes up the file of an earlier read. One that cannot be read is
// as none.
func (c *Catalog) load() {
	f, err := os.Open(c.file)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxKept+1))
	if err != nil || len(raw) > maxKept {
		return
	}
	var held kept
	if err := json.Unmarshal(raw, &held); err != nil {
		return
	}
	items, sequence, err := parse(held.List)
	if err != nil {
		return
	}
	c.items, c.sequence, c.readAt = items, sequence, held.ReadAt
}

// Get answers the list as it was last read.
func (c *Catalog) Get() List {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := List{Items: slices.Clone(c.items), ReadAt: c.readAt, State: Current}
	// A clock set back a day is as old as one day later.
	switch {
	case c.unreadable:
		l.Items, l.State = nil, Unreadable
	case c.readAt.IsZero() || c.now().Sub(c.readAt).Abs() > trusted:
		l.State = Old
	}
	return l
}

// Addable answers the skill id of a list that a skill can be added
// from.
func (c *Catalog) Addable(id string) (Item, error) {
	l := c.Get()
	if l.State != Current {
		return Item{}, ErrOld
	}
	i := slices.IndexFunc(l.Items, func(one Item) bool { return one.ID == id })
	if i < 0 {
		return Item{}, ErrNotListed
	}
	return l.Items[i], nil
}

// Freshen reads the list again where it was last tried longer ago than
// fresh.
func (c *Catalog) Freshen(ctx context.Context) error {
	c.mu.Lock()
	recent := !c.tried.IsZero() && c.now().Sub(c.tried).Abs() < fresh
	c.mu.Unlock()
	if recent {
		return nil
	}
	return c.Read(ctx)
}

// Read reads the list again. A read that fails, and one that answers a
// list published before the one held, leaves the last one in place.
func (c *Catalog) Read(ctx context.Context) error {
	c.reading.Lock()
	defer c.reading.Unlock()
	raw, items, sequence, err := c.fetch(ctx)
	now := c.now()
	c.mu.Lock()
	c.tried = now
	// Else what was taken off the list could be put back by serving an
	// earlier file again.
	if err == nil && sequence < c.sequence {
		err = errBehind
	}
	switch {
	case errors.Is(err, errFormat):
		c.unreadable = true
	case err == nil:
		c.items, c.sequence, c.readAt, c.unreadable = items, sequence, now, false
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	return c.keep(kept{ReadAt: now, List: raw})
}

func (c *Catalog) fetch(ctx context.Context) ([]byte, []Item, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address, nil)
	if err != nil {
		return nil, nil, 0, errorx.Wrap(errRead, err.Error())
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, nil, 0, errorx.Wrap(errRead, err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, 0, errorx.Wrap(errRead, "it answered "+resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	switch {
	case err != nil:
		return nil, nil, 0, errorx.Wrap(errRead, err.Error())
	case len(raw) > maxBytes:
		return nil, nil, 0, errorx.Wrap(errRead, "it is too long")
	}
	items, sequence, err := parse(raw)
	return raw, items, sequence, err
}

// parse answers the entries of a list that are as the list says, and
// the list's sequence, zero where it names none.
func parse(raw []byte) ([]Item, int64, error) {
	var form struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &form); err != nil {
		return nil, 0, errorx.Wrap(errRead, "it is not JSON")
	}
	// Before the items: a later format may hold them otherwise.
	if form.Format != format {
		return nil, 0, errFormat
	}
	var list struct {
		Sequence int64             `json:"sequence"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, 0, errorx.Wrap(errRead, "it is not a list")
	}
	items := []Item{}
	seen := map[string]bool{}
	for _, one := range list.Items {
		var item Item
		if err := json.Unmarshal(one, &item); err != nil || seen[item.ID] || !holds(item) {
			// The ID alone: no log holds a skill's words.
			slog.Warn("an entry of the list of public skills is left out", "id", loggable(item.ID))
			continue
		}
		seen[item.ID] = true
		items = append(items, item)
	}
	return items, list.Sequence, nil
}

// holds says whether item is as it says and as a skill is to be.
func holds(item Item) bool {
	if !idForm.MatchString(item.ID) || item.Version < 1 || item.SHA256 != skilltext.Sum(item.Body) ||
		!strings.HasPrefix(item.Source.Repository, "https://") || !commitForm.MatchString(item.Source.Commit) {
		return false
	}
	// A carriage return would be dropped from the text as it is kept, so
	// that another text than the shown one were kept.
	if strings.Contains(item.Body, "\r") || !skilltext.Visible(item.License.Text) {
		return false
	}
	for _, line := range []string{item.Source.Author, item.Source.Repository, item.Source.Path, item.License.SPDX} {
		if !skilltext.Plain(line) {
			return false
		}
	}
	for _, shown := range []skilltext.Text{
		{Name: item.Name.Ko, Summary: item.Summary.Ko, Body: item.Body},
		{Name: item.Name.En, Summary: item.Summary.En, Body: item.Body},
	} {
		if skilltext.Check(shown) != nil {
			return false
		}
	}
	return true
}

// loggable is id where it is of an ID's form, and nothing otherwise.
func loggable(id string) string {
	if idForm.MatchString(id) && len(id) <= 100 {
		return id
	}
	return ""
}

// keep writes the file whole or not at all.
func (c *Catalog) keep(held kept) error {
	// Not escaped for HTML, which would make the file longer than the
	// list it was read as.
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(held); err != nil {
		return errorx.Wrap(err, "keep the list of public skills")
	}
	f, err := os.CreateTemp(filepath.Dir(c.file), filepath.Base(c.file)+".*")
	if err != nil {
		return errorx.Wrap(err, "keep the list of public skills")
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(raw.Bytes())
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(f.Name(), c.file)
	}
	if err != nil {
		return errorx.Wrap(err, "keep the list of public skills")
	}
	return nil
}
