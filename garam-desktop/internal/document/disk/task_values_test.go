package disk

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/lib/cowork"
)

// A node names none of a task's own values, so a write of the node must
// not lose them.
func TestATasksOwnValuesOutlastAChangeAndAMove(t *testing.T) {
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	drawer, err := s.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "drawer", Type: document.NodeDrawer})
	require.NoError(t, err)
	node, err := s.CreateNode(t.Context(), "owner", document.NodeDraft{Name: "task", Type: document.NodePage})
	require.NoError(t, err)
	held := map[cowork.PropertyID]json.RawMessage{
		cowork.PropertyNext:        json.RawMessage(`"kim"`),
		cowork.PropertyRequestedBy: json.RawMessage(`"lee"`),
		cowork.PropertyOrigin:      json.RawMessage(`"page/abc"`),
	}
	p := s.pages[node.ID]
	p.Properties = maps.Clone(held)
	require.NoError(t, s.seal(p))

	body := "changed"
	changed, err := s.ChangeNode(t.Context(), "owner", node.ID, document.NodeChange{Version: node.Version, Body: &body})
	require.NoError(t, err)
	assert.Equal(t, held, s.pages[node.ID].Properties)

	_, err = s.MoveNode(t.Context(), "owner", node.ID, document.NodeMove{Parent: drawer.Path, Name: changed.Name})
	require.NoError(t, err)
	assert.Equal(t, held, s.pages[node.ID].Properties)
	assert.Empty(t, changed.Properties, "a node shows none of them")
}
