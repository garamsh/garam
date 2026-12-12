package goja_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/goja"
)

func TestEngine_EditsMergeAcrossTwoDocuments(t *testing.T) {
	e, err := goja.New()
	require.NoError(t, err)

	a, err := e.Open(nil)
	require.NoError(t, err)
	defer a.Close()
	_, err = a.Edit([]document.Op{{Insert: "plan 🌱 here"}})
	require.NoError(t, err)
	state, err := a.State()
	require.NoError(t, err)

	b, err := e.Open(state)
	require.NoError(t, err)
	defer b.Close()
	// "plan 🌱 " is 8 UTF-16 units: the emoji takes two.
	fromA, err := a.Edit([]document.Op{{Retain: 8}, {Delete: 4}, {Insert: "there"}})
	require.NoError(t, err)
	fromB, err := b.Edit([]document.Op{{Insert: "The "}})
	require.NoError(t, err)
	require.NoError(t, a.Apply(fromB))
	require.NoError(t, b.Apply(fromA))

	textA, err := a.Text()
	require.NoError(t, err)
	textB, err := b.Text()
	require.NoError(t, err)
	assert.Equal(t, "The plan 🌱 there", textA)
	assert.Equal(t, textA, textB)
}

func TestEngine_RefusesWhatYjsCannotDecodeAndADeltaPastTheContent(t *testing.T) {
	e, err := goja.New()
	require.NoError(t, err)
	c, err := e.Open(nil)
	require.NoError(t, err)
	defer c.Close()
	_, err = c.Edit([]document.Op{{Insert: "abc"}})
	require.NoError(t, err, "control: a delta inside the content is taken")

	require.Error(t, c.Apply([]byte{0xff, 0xff, 0xff}))
	_, err = c.Edit([]document.Op{{Retain: 3}, {Delete: 1}})
	require.Error(t, err)
	text, err := c.Text()
	require.NoError(t, err)
	assert.Equal(t, "abc", text)
}

func TestEngine_StateVectorGrowsWithEditsAndDiffersBetweenDocuments(t *testing.T) {
	e, err := goja.New()
	require.NoError(t, err)
	a, err := e.Open(nil)
	require.NoError(t, err)
	defer a.Close()
	empty, err := a.StateVector()
	require.NoError(t, err)

	_, err = a.Edit([]document.Op{{Insert: "plan"}})
	require.NoError(t, err)
	edited, err := a.StateVector()
	require.NoError(t, err)
	assert.NotEqual(t, empty, edited, "an edit moves the vector")

	state, err := a.State()
	require.NoError(t, err)
	b, err := e.Open(state)
	require.NoError(t, err)
	defer b.Close()
	copied, err := b.StateVector()
	require.NoError(t, err)
	assert.Equal(t, edited, copied, "a copy of the state holds the same edits")
}

func TestEngine_SnapshotTellsADeletionThatTheStateVectorDoesNot(t *testing.T) {
	e, err := goja.New()
	require.NoError(t, err)
	a, err := e.Open(nil)
	require.NoError(t, err)
	defer a.Close()
	_, err = a.Edit([]document.Op{{Insert: "plan"}})
	require.NoError(t, err)
	before, err := a.Snapshot()
	require.NoError(t, err)
	vector, err := a.StateVector()
	require.NoError(t, err)

	_, err = a.Edit([]document.Op{{Delete: 1}})
	require.NoError(t, err)
	after, err := a.Snapshot()
	require.NoError(t, err)
	sameVector, err := a.StateVector()
	require.NoError(t, err)
	assert.Equal(t, vector, sameVector, "a deletion adds no edit to the vector")
	assert.NotEqual(t, before, after, "the snapshot holds the deletion")
}
