package catalog_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
	"github.com/garamsh/garam/lib/skilltext"
)

func item(id, body string) catalog.Item {
	return catalog.Item{
		ID: id, Version: 1,
		Name: catalog.Words{Ko: "이름", En: "Name"}, Summary: catalog.Words{Ko: "소개", En: "Line"},
		Categories: []string{"docs"}, Body: body, SHA256: skilltext.Sum(body),
		Source: catalog.Source{Author: "A", Repository: "https://github.com/a/b", Path: "c", Commit: strings.Repeat("d", 40)},
	}
}

// published is a release storage whose list is what list holds.
type published struct {
	list  string
	code  int
	reads int
	now   time.Time
	url   string
}

func storage(t *testing.T) *published {
	t.Helper()
	p := &published{code: http.StatusOK, now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Where a redirect points, the same list is served.
		if r.URL.Path == "/garam/other" {
			_, _ = io.WriteString(w, p.list)
			return
		}
		if r.URL.Path != "/garam/skills/v1/catalog.json" {
			http.NotFound(w, r)
			return
		}
		p.reads++
		if p.code == http.StatusFound {
			http.Redirect(w, r, "/garam/other", p.code)
			return
		}
		w.WriteHeader(p.code)
		_, _ = io.WriteString(w, p.list)
	}))
	t.Cleanup(server.Close)
	p.url = server.URL + "/garam"
	return p
}

func (p *published) holds(t *testing.T, format int, items ...catalog.Item) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"format": format, "items": items})
	require.NoError(t, err)
	p.list = string(raw)
}

func (p *published) open(file string) *catalog.Catalog {
	return catalog.New(p.url, file, nil, func() time.Time { return p.now })
}

func ids(l catalog.List) []string {
	var out []string
	for _, one := range l.Items {
		out = append(out, one.ID)
	}
	return out
}

func TestRead_LeavesOutAnEntryThatIsNotAsItSays(t *testing.T) {
	p := storage(t)
	other := item("other-hash", "Text.\n")
	other.SHA256 = skilltext.Sum("another\n")
	unseen := item("unseen", "a\u202eb\n")
	nameless := item("nameless", "Text.\n")
	nameless.Name.Ko = ""
	link := item("a-link", "Text.\n")
	link.Source.Repository = "javascript:alert(1)"
	version := item("no-version", "Text.\n")
	version.Version = 0
	held := []catalog.Item{
		item("good", "Text.\n"), other, unseen, nameless, link, version, item("good", "Twice.\n"),
		item("Not An ID", "Text.\n"), item("returns", "one\r\ntwo\n"),
	}
	for id, spoil := range map[string]func(*catalog.Item){
		"path":         func(i *catalog.Item) { i.Source.Path = "a\u202eb" },
		"repository":   func(i *catalog.Item) { i.Source.Repository = "https://github.com/a/\u200bb" },
		"author":       func(i *catalog.Item) { i.Source.Author = "A\nB" },
		"spdx":         func(i *catalog.Item) { i.License.SPDX = "MIT\u2066" },
		"licence-text": func(i *catalog.Item) { i.License.Text = "as is\u202e" },
		"short-commit": func(i *catalog.Item) { i.Source.Commit = "abcdef1" },
		"a-reference":  func(i *catalog.Item) { i.Source.Commit = "main" },
	} {
		one := item(id, "Text.\n")
		spoil(&one)
		held = append(held, one)
	}
	p.holds(t, 1, held...)
	c := p.open(filepath.Join(t.TempDir(), "list.json"))
	require.NoError(t, c.Read(t.Context()))
	got := c.Get()
	assert.Equal(t, []string{"good"}, ids(got))
	assert.Equal(t, "Text.\n", got.Items[0].Body)
	assert.Equal(t, catalog.Current, got.State)

	_, err := c.Addable("other-hash")
	assert.ErrorIs(t, err, catalog.ErrNotListed)
}

func TestRead_KeepsTheLastListForWhereThereIsNoNetwork(t *testing.T) {
	p := storage(t)
	p.holds(t, 1, item("one", "Text.\n"))
	file := filepath.Join(t.TempDir(), "list.json")
	c := p.open(file)
	assert.Equal(t, catalog.Old, c.Get().State, "nothing was ever read")
	require.NoError(t, c.Read(t.Context()))

	p.code = http.StatusServiceUnavailable
	later := p.open(file)
	assert.Error(t, later.Read(t.Context()))
	assert.Equal(t, []string{"one"}, ids(later.Get()))
	assert.Equal(t, p.now, later.Get().ReadAt)

	p.now = p.now.Add(24 * time.Hour)
	_, err := later.Addable("one")
	require.NoError(t, err)
	p.now = p.now.Add(time.Second)
	got := later.Get()
	assert.Equal(t, catalog.Old, got.State)
	assert.Equal(t, []string{"one"}, ids(got), "an old list is still shown")
	_, err = later.Addable("one")
	assert.ErrorIs(t, err, catalog.ErrOld)

	p.now = p.now.Add(-72 * time.Hour)
	assert.Equal(t, catalog.Old, later.Get().State, "a clock set back")
}

func TestRead_DropsWhatWasTakenOffTheList(t *testing.T) {
	p := storage(t)
	p.holds(t, 1, item("one", "Text.\n"), item("two", "Text.\n"))
	file := filepath.Join(t.TempDir(), "list.json")
	c := p.open(file)
	require.NoError(t, c.Read(t.Context()))
	p.holds(t, 1, item("two", "Text.\n"))
	require.NoError(t, c.Read(t.Context()))
	assert.Equal(t, []string{"two"}, ids(c.Get()))
	_, err := c.Addable("one")
	assert.ErrorIs(t, err, catalog.ErrNotListed)
	assert.Equal(t, []string{"two"}, ids(p.open(file).Get()))
}

// publishedAt is holds with the list's sequence.
func (p *published) publishedAt(t *testing.T, sequence int64, items ...catalog.Item) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"format": 1, "sequence": sequence, "items": items})
	require.NoError(t, err)
	p.list = string(raw)
}

func TestRead_TakesNoListPublishedBeforeTheOneHeld(t *testing.T) {
	p := storage(t)
	file := filepath.Join(t.TempDir(), "catalog.json")
	c := p.open(file)
	p.holds(t, 1, item("taken-off", "Text.\n"))
	require.NoError(t, c.Read(t.Context()), "a list that names no sequence is read")
	p.publishedAt(t, 20, item("kept", "Text.\n"))
	require.NoError(t, c.Read(t.Context()))
	readAt := p.now
	p.now = p.now.Add(time.Hour)

	for name, earlier := range map[string]func(){
		"a lower sequence": func() { p.publishedAt(t, 19, item("taken-off", "Text.\n")) },
		"no sequence":      func() { p.holds(t, 1, item("taken-off", "Text.\n")) },
	} {
		earlier()
		// Also by the app started again, which has the file alone.
		for _, one := range []*catalog.Catalog{c, p.open(file)} {
			require.Error(t, one.Read(t.Context()), name)
			assert.Equal(t, []string{"kept"}, ids(one.Get()), name)
			assert.Equal(t, readAt, one.Get().ReadAt, "%s: the list grows old as if it was not read", name)
		}
	}

	p.publishedAt(t, 20, item("kept", "Text.\n"))
	require.NoError(t, c.Read(t.Context()), "the same list is read again")
	p.publishedAt(t, 21, item("next", "Text.\n"))
	require.NoError(t, c.Read(t.Context()))
	assert.Equal(t, []string{"next"}, ids(c.Get()))
}

func TestRead_SaysTheAppIsTooOldForALaterFormat(t *testing.T) {
	p := storage(t)
	p.holds(t, 1, item("one", "Text.\n"))
	c := p.open(filepath.Join(t.TempDir(), "list.json"))
	require.NoError(t, c.Read(t.Context()))
	p.list = `{"format":2,"items":{"by":"id"}}`
	assert.Error(t, c.Read(t.Context()))
	got := c.Get()
	assert.Equal(t, catalog.Unreadable, got.State)
	assert.Empty(t, got.Items)
	_, err := c.Addable("one")
	assert.ErrorIs(t, err, catalog.ErrOld)
}

func TestRead_RefusesARedirectAndAListPastItsBound(t *testing.T) {
	p := storage(t)
	c := p.open(filepath.Join(t.TempDir(), "list.json"))
	p.holds(t, 1, item("one", "Text.\n"))
	p.code = http.StatusFound
	assert.Error(t, c.Read(t.Context()))
	assert.Equal(t, 1, p.reads)

	p.code = http.StatusOK
	p.holds(t, 1, item("one", "Text.\n"))
	p.list += strings.Repeat(" ", 4<<20)
	assert.Error(t, c.Read(t.Context()))
	assert.Empty(t, c.Get().Items)
}

func TestFreshen_ReadsAgainAfterFiveMinutes(t *testing.T) {
	p := storage(t)
	p.holds(t, 1, item("one", "Text.\n"))
	c := p.open(filepath.Join(t.TempDir(), "list.json"))
	require.NoError(t, c.Freshen(t.Context()))
	p.now = p.now.Add(5*time.Minute - time.Second)
	require.NoError(t, c.Freshen(t.Context()))
	assert.Equal(t, 1, p.reads)
	p.now = p.now.Add(time.Second)
	require.NoError(t, c.Freshen(t.Context()))
	assert.Equal(t, 2, p.reads)
}

func TestNew_ReadsNoMoreOfTheKeptFileThanTheListMayHold(t *testing.T) {
	p := storage(t)
	// Characters that JSON may escape, which the file is not to grow by.
	long := item("one", "Text.\n")
	long.License.Text = strings.Repeat("<", 1<<20)
	raw, err := json.Marshal(map[string]any{"format": 1, "items": []catalog.Item{long}})
	require.NoError(t, err)
	p.list = strings.NewReplacer(`\u003c`, "<").Replace(string(raw))
	file := filepath.Join(t.TempDir(), "list.json")
	require.NoError(t, p.open(file).Read(t.Context()))
	assert.Equal(t, []string{"one"}, ids(p.open(file).Get()))
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Less(t, info.Size(), int64(len(p.list)+1<<10))

	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString(strings.Repeat(" ", 4<<20))
	require.NoError(t, err)
	require.NoError(t, f.Close())
	assert.Empty(t, p.open(file).Get().Items)
}
