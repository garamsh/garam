package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// writers records who each write was made as.
type writers struct {
	document.Service
	as  []string
	see func(document.Event)
}

func (w *writers) Watch(see func(document.Event)) func() {
	w.see = see
	return func() {}
}

// sent records the events the page was sent.
type sent struct {
	names []string
	data  []any
}

func (s *sent) emit(event string, data any) {
	s.names = append(s.names, event)
	s.data = append(s.data, data)
}

func (w *writers) Create(_ context.Context, author string, _ document.Draft) (document.Document, error) {
	w.as = append(w.as, author)
	return document.Document{}, nil
}

func (w *writers) Change(_ context.Context, editor, _ string, _ document.Draft) (document.Document, error) {
	w.as = append(w.as, editor)
	return document.Document{}, nil
}

func (w *writers) Get(_ context.Context, id string) (document.Document, error) {
	return document.Document{
		Summary: document.Summary{ID: id, Format: document.FormatHTML},
		Content: `<p onclick="x()">kept</p><script>x()</script>`,
	}, nil
}

func TestDocumentService_ShowsTheHTMLKept(t *testing.T) {
	shown, err := app.NewDocumentService(&writers{}, (&sent{}).emit).DocumentHTML(t.Context(), "d1")

	require.NoError(t, err)
	assert.Equal(t, "<p>kept</p>", shown)
}

func TestDocumentService_WritesAsTheOwner(t *testing.T) {
	w := &writers{}
	s := app.NewDocumentService(w, (&sent{}).emit)

	_, err := s.CreateDocument(t.Context(), document.Draft{Title: "Plan"})
	require.NoError(t, err)
	_, err = s.ChangeDocument(t.Context(), "d1", document.Draft{Title: "Plan"})
	require.NoError(t, err)

	assert.Equal(t, []string{participant.OwnerID, participant.OwnerID}, w.as)
}

func TestDocumentService_SendsThePageEachChange(t *testing.T) {
	w := &writers{}
	page := &sent{}
	app.NewDocumentService(w, page.emit)

	w.see(document.Event{Kind: document.EventUpdate, Document: "d1", Update: []byte{1, 2}, Session: "s1"})
	w.see(document.Event{Kind: document.EventChanged, Document: "d2"})

	assert.Equal(t, []string{app.DocumentUpdate, app.DocumentChanged}, page.names)
	assert.Equal(t, []any{
		app.DocumentUpdated{Document: "d1", Update: []byte{1, 2}, Session: "s1"},
		app.DocumentNamed{Document: "d2"},
	}, page.data)
}

func TestCoworkService_WritesAsTheOwnerAndTellsThePageWhatChanged(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(root, time.Now)
	require.NoError(t, err)
	var told []app.CoworkNamed
	pins := disk.OpenPins(disk.PinsPath(filepath.Join(t.TempDir(), "hub.db")))
	s := app.NewCoworkService(store, pins, func(event string, data any) {
		assert.Equal(t, app.CoworkChanged, event)
		told = append(told, data.(app.CoworkNamed))
	})
	assert.Equal(t, root, s.CoworkLocation())

	n, err := s.CreateCoworkNode(t.Context(), document.NodeDraft{Name: "Plan"})
	require.NoError(t, err)
	assert.Equal(t, participant.OwnerID, n.Author)
	_, err = s.CreateCoworkNode(t.Context(), document.NodeDraft{Name: "Plan"})
	require.ErrorIs(t, err, document.ErrTaken)
	assert.Equal(t, []app.CoworkNamed{{Node: n.ID}}, told, "a refused write tells nothing")

	found, err := s.SearchCowork(t.Context(), "", "plan")
	require.NoError(t, err)
	require.Len(t, found, 1)

	require.NoError(t, s.PinCoworkNode(t.Context(), "", n.ID))
	pinned, err := s.CoworkPins(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, []string{n.ID}, pinned)
	tree, err := s.CoworkTree(t.Context())
	require.NoError(t, err)
	require.Len(t, tree, 1)
}
