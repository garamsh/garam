package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// writers records who each write was made as.
type writers struct {
	document.Service
	as []string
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
	shown, err := app.NewDocumentService(&writers{}).DocumentHTML(t.Context(), "d1")

	require.NoError(t, err)
	assert.Equal(t, "<p>kept</p>", shown)
}

func TestDocumentService_WritesAsTheOwner(t *testing.T) {
	w := &writers{}
	s := app.NewDocumentService(w)

	_, err := s.CreateDocument(t.Context(), document.Draft{Title: "Plan"})
	require.NoError(t, err)
	_, err = s.ChangeDocument(t.Context(), "d1", document.Draft{Title: "Plan"})
	require.NoError(t, err)

	assert.Equal(t, []string{participant.OwnerID, participant.OwnerID}, w.as)
}
