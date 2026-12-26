package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// images records the images put as whom.
type images struct {
	document.Service
	as []string
}

func (i *images) PutImage(_ context.Context, editor, _ string, _ document.Image) error {
	i.as = append(i.as, editor)
	return nil
}

func TestDocumentService_PutsACanvasImageAsTheOwner(t *testing.T) {
	i := &images{}

	require.NoError(t, app.NewDocumentService(i).PutCanvasImage(t.Context(), "c1", document.Image{ID: "f1"}))

	assert.Equal(t, []string{participant.OwnerID}, i.as)
}

func TestCoworkService_WritesAsTheOwnerAndTellsThePageWhatChanged(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	store, err := disk.Open(t.Context(), root, &pagetest.Keyring{}, time.Now)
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
