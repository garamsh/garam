package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// The reply is made before the task ends, so a turn marked in between
// leaves its mark on the reply as it is kept.
func TestRepositoryFinish_AReplyTakesTheMarkItsTaskHasThen(t *testing.T) {
	_, r := openHub(t)
	ctx := t.Context()
	require.NoError(t, r.Add(ctx, chat("asked", "owner", "mira"), "mira"))
	require.NoError(t, r.MarkTurn(ctx, "mira", "asked", message.MarkOutside))
	reply := chat("reply", "mira", "owner")

	ended, err := r.Finish(ctx, "asked", message.TaskDone, "", &reply)

	require.NoError(t, err)
	require.True(t, ended)
	got, err := r.Message(ctx, "reply")
	require.NoError(t, err)
	assert.Equal(t, message.MarkOutside, got.Marks)
}

// A release from before marks keeps what is outside and no mark, and
// what it kept reads as marked.
func TestRepositoryMessage_WhatBeganOutsideReadsAsMarked(t *testing.T) {
	db, r := openHub(t)
	ctx := t.Context()
	for column, value := range map[string]string{"outside": "noor", "standing": "out_of_org"} {
		m := chat(column, "owner", "mira")
		m.Chain = column
		require.NoError(t, r.Add(ctx, m, "mira"))
		_, err := db.Exec("UPDATE messages SET marks = 0, "+column+" = ? WHERE id = ?", value, column)
		require.NoError(t, err)

		got, err := r.Message(ctx, column)
		require.NoError(t, err)
		assert.Equal(t, message.MarkOutside, got.Marks, column)
		begun, err := r.BegunOutside(ctx, column)
		require.NoError(t, err)
		assert.True(t, begun, column)
	}
}

// Where a message was given and that a card was pressed are kept apart.
func TestRepositoryMessage_KeepsHereAndPressedApart(t *testing.T) {
	_, r := openHub(t)
	ctx := t.Context()
	for id, given := range map[string]struct{ here, pressed bool }{"here": {here: true}, "pressed": {pressed: true}} {
		m := chat(id, "owner", "mira")
		m.Chain, m.Here, m.Pressed = id, given.here, given.pressed
		require.NoError(t, r.Add(ctx, m, "mira"))

		got, err := r.Message(ctx, id)

		require.NoError(t, err)
		assert.Equal(t, given.here, got.Here, id)
		assert.Equal(t, given.pressed, got.Pressed, id)
	}
}
