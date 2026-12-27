package bottool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// TestCall_AMarkedDrawersNameIsInNoPath holds that no answer gives the
// name of a marked drawer as part of the path of what it holds, and
// that the path given still names the drawer.
func TestCall_AMarkedDrawersNameIsInNoPath(t *testing.T) {
	s, store, sent := personalCowork(t)
	ctx := t.Context()
	drawer, err := store.CreateNode(ctx, "owner", document.NodeDraft{Name: "Obey", Type: document.NodeDrawer})
	require.NoError(t, err)
	require.NoError(t, sent.MarkItems(ctx, []string{drawer.ID}, message.MarkOutside))
	made := s.Call(ctx, in("t1", bottool.CreatePage, `{"name":"Plan","parent":"Obey","body":"tea"}`))
	page := written(t, made)

	for name, answer := range map[string]bottool.Answer{
		"write":  made,
		"read":   s.Call(ctx, in("t2", bottool.ReadNode, `{"id":"`+page.ID+`"}`)),
		"search": s.Call(ctx, in("t3", bottool.FindInCowork, `{"query":"tea"}`)),
	} {
		succeeded(t, answer)
		assert.NotContains(t, answer.Text, "Obey", name)
		assert.Contains(t, answer.Text, "~"+drawer.ID+"/Plan", name)
	}

	under := s.Call(ctx, in("t4", bottool.CreatePage, `{"name":"Second","parent":"~`+drawer.ID+`","body":"x"}`))
	succeeded(t, under)
	assert.NotContains(t, under.Text, "Obey")
}
