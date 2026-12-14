package disk_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

func TestBacklinks_AreTheNodesWhoseBodyLinksItByPathOutsideTheTrash(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	target := create(t, s, document.NodeDraft{Name: "Deploy recovery"})
	links := "Fix it by " + document.LinkTo(target.Name, target.ID) + "."
	self := document.LinkTo("me", target.ID)
	_, err := s.ChangeNode(ctx, "owner", target.ID, document.NodeChange{Body: &self, Version: target.Version})
	require.NoError(t, err)
	later := create(t, s, document.NodeDraft{Name: "Weekly sync", Body: &links})
	earlier := create(t, s, document.NodeDraft{Name: "Release notes", Body: &links})
	gone := create(t, s, document.NodeDraft{Name: "Old notes", Body: &links})
	_, err = s.TrashNode(ctx, "owner", gone.ID)
	require.NoError(t, err)
	named := "# Deploy recovery\n" + target.ID
	create(t, s, document.NodeDraft{Name: "Heading", Body: &named})

	back, err := s.Backlinks(ctx, target.ID)

	require.NoError(t, err)
	require.Len(t, back, 2, "the trash, the node itself and a page naming it unlinked are left out")
	assert.Equal(t, earlier.ID, back[0].ID, "by path")
	assert.Equal(t, later.ID, back[1].ID)
	assert.Empty(t, back[0].Body)
	_, err = s.Backlinks(ctx, "nope")
	assert.ErrorIs(t, err, document.ErrUnknownNode)
}
