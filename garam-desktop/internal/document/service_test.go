package document_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/goja"
	documentsqlite "github.com/garamsh/garam/garam-desktop/internal/document/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

var start = time.Date(2026, time.December, 11, 10, 0, 0, 0, time.UTC)

type noDaemon struct{ participant.Bots }

// hub is documents over a hub.db that outlives a run of the app, with
// the owner, the bots mira and juno and the group crew, which mira
// leads.
type hub struct {
	t      *testing.T
	path   string
	db     *sql.DB
	now    time.Time
	engine document.Engine
	// events is what the service told its watcher since the last open,
	// and see whom it is passed on to.
	events []document.Event
	see    []func(document.Event)
	document.Service
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{t: t, path: filepath.Join(t.TempDir(), "hub.db"), now: start}
	h.open()
	ctx := context.Background()
	participants := participant.NewService(sqlite.New(h.db), noDaemon{})
	require.NoError(t, participants.EnsureOwner(ctx, "Noor"))
	for _, bot := range []string{"mira", "juno"} {
		require.NoError(t, sqlite.New(h.db).Add(ctx, participant.Participant{
			ID: bot, Kind: participant.KindBot, Name: bot,
		}))
	}
	_, err := participants.CreateGroup(ctx, participant.NewGroup{Name: "crew", Lead: "mira", Members: []string{"mira"}})
	require.NoError(t, err)
	return h
}

// open starts the app over the hub's database, closing the last run.
func (h *hub) open() {
	h.t.Helper()
	if h.db != nil {
		require.NoError(h.t, h.db.Close())
	}
	db, err := store.Open(context.Background(), h.path)
	require.NoError(h.t, err)
	h.t.Cleanup(func() { _ = db.Close() })
	h.db = db
	engine, err := goja.New()
	require.NoError(h.t, err)
	h.engine, h.events, h.see = engine, nil, nil
	h.Service = document.NewService(documentsqlite.New(db),
		participant.NewService(sqlite.New(db), noDaemon{}), engine, func() time.Time { return h.now })
	h.Watch(func(e document.Event) {
		h.events = append(h.events, e)
		for _, see := range h.see {
			see(e)
		}
	})
}

func draft(title string) document.Draft {
	return document.Draft{Title: title, Description: "what it is", Content: "# Plan\n\nfirst", Format: document.FormatMarkdown}
}

func TestDocument_IsKeptChangedAndRemovedAcrossARestart(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()

	created, err := h.Create(ctx, participant.OwnerID, draft("  Plan  "))
	require.NoError(t, err)
	assert.Equal(t, "Plan", created.Title)
	h.now = start.Add(time.Minute)
	other, err := h.Create(ctx, "mira", document.Draft{Title: "Notes", Content: "<p>hi</p>", Format: document.FormatHTML})
	require.NoError(t, err)

	h.open()
	got, err := h.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created, got)
	listed, err := h.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []document.Summary{other.Summary, created.Summary}, listed, "the one changed last first")

	h.now = start.Add(2 * time.Minute)
	changed, err := h.Change(ctx, participant.OwnerID, created.ID, document.Draft{
		Title: "Plan v2", Description: "", Content: "plain", Format: document.FormatText,
	})
	require.NoError(t, err)

	h.open()
	got, err = h.Get(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, changed, got)
	assert.Equal(t, document.Document{
		Summary: document.Summary{
			ID: created.ID, Title: "Plan v2", Format: document.FormatText, Version: 2,
			Author: participant.OwnerID, Editor: participant.OwnerID, CreatedAt: start, ChangedAt: start.Add(2 * time.Minute),
		},
		Content: "plain",
	}, got)
	listed, err = h.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []document.Summary{got.Summary, other.Summary}, listed, "the one changed last first")

	require.NoError(t, h.Remove(ctx, participant.OwnerID, created.ID))
	h.open()
	_, err = h.Get(ctx, created.ID)
	require.ErrorIs(t, err, document.ErrUnknown)
	listed, err = h.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []document.Summary{other.Summary}, listed)
}

func TestDocument_TheWriterIsTheCaller(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()

	created, err := h.Create(ctx, "mira", document.Draft{
		Title: "By mira", Content: `{"author":"owner"} author: owner`, Format: document.FormatText,
	})
	require.NoError(t, err)
	assert.Equal(t, "mira", created.Author)
	assert.Equal(t, "mira", created.Editor)

	changed, err := h.Change(ctx, participant.OwnerID, created.ID, draft("By mira, changed by the owner"))
	require.NoError(t, err)
	assert.Equal(t, "mira", changed.Author, "the author stays who created it")
	assert.Equal(t, participant.OwnerID, changed.Editor)

	for name, writer := range map[string]string{"no participant": "nobody", "a group": "crew"} {
		t.Run(name, func(t *testing.T) {
			_, err := h.Create(ctx, writer, draft("Plan"))
			require.ErrorIs(t, err, document.ErrAuthor)
			_, err = h.Change(ctx, writer, created.ID, draft("Plan"))
			require.ErrorIs(t, err, document.ErrAuthor)
		})
	}
}

func TestDocument_RefusesWhatItCannotKeep(t *testing.T) {
	h := newHub(t)
	ctx := t.Context()
	kept, err := h.Create(ctx, participant.OwnerID, draft("Plan"))
	require.NoError(t, err)

	for name, c := range map[string]struct {
		change func(*document.Draft)
		want   error
	}{
		"no title":               {func(d *document.Draft) { d.Title = "" }, document.ErrTitle},
		"a blank title":          {func(d *document.Draft) { d.Title = " \t\n" }, document.ErrTitle},
		"a title too long":       {func(d *document.Draft) { d.Title = strings.Repeat("가", document.MaxTitleRunes+1) }, document.ErrTitle},
		"a description too long": {func(d *document.Draft) { d.Description = strings.Repeat("x", document.MaxDescribeRunes+1) }, document.ErrDescription},
		"another format":         {func(d *document.Draft) { d.Format = "pdf" }, document.ErrFormat},
		"no format":              {func(d *document.Draft) { d.Format = "" }, document.ErrFormat},
		"content over the limit": {func(d *document.Draft) { d.Content = strings.Repeat("x", document.MaxContentBytes+1) }, document.ErrTooLarge},
		"content not UTF-8":      {func(d *document.Draft) { d.Content = "\xff" }, document.ErrEncoding},
		"a control character":    {func(d *document.Draft) { d.Content = "a\x00b" }, document.ErrEncoding},
		"an escape in a title":   {func(d *document.Draft) { d.Title = "Plan\x1b[31m" }, document.ErrEncoding},
	} {
		t.Run(name, func(t *testing.T) {
			d := draft("Plan")
			c.change(&d)

			_, err := h.Create(ctx, participant.OwnerID, d)
			require.ErrorIs(t, err, c.want)
			_, err = h.Change(ctx, participant.OwnerID, kept.ID, d)
			require.ErrorIs(t, err, c.want)
		})
	}
	got, err := h.Get(ctx, kept.ID)
	require.NoError(t, err)
	assert.Equal(t, kept, got, "a refused change keeps nothing")

	t.Run("content at the limit, with tabs and line breaks", func(t *testing.T) {
		d := draft("Large")
		d.Content = strings.Repeat("x\t\r\n", document.MaxContentBytes/4)
		_, err := h.Create(ctx, participant.OwnerID, d)
		require.NoError(t, err)
	})
	t.Run("a document it does not hold", func(t *testing.T) {
		_, err := h.Get(ctx, "none")
		require.ErrorIs(t, err, document.ErrUnknown)
		_, err = h.Change(ctx, participant.OwnerID, "none", draft("Plan"))
		require.ErrorIs(t, err, document.ErrUnknown)
		require.ErrorIs(t, h.Remove(ctx, participant.OwnerID, "none"), document.ErrUnknown)
	})
}

func TestList_CarriesNoContent(t *testing.T) {
	h := newHub(t)
	_, err := h.Create(t.Context(), participant.OwnerID, draft("Plan"))
	require.NoError(t, err)

	listed, err := h.List(t.Context())
	require.NoError(t, err)
	data, err := json.Marshal(listed)
	require.NoError(t, err)

	assert.NotContains(t, string(data), "content")
	assert.NotContains(t, string(data), "first")
}
