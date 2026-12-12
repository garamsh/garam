package bottool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

func TestCall_KeepsTheToolUseOfATask(t *testing.T) {
	m := &messages{}
	s := bottool.NewService(m, participants{}, newDocuments(), newProducts(), &orders{}, owned(), nil)

	s.Call(t.Context(), bottool.Call{Bot: "mira", Task: "m1", Name: bottool.ListParticipants})
	s.Call(t.Context(), bottool.Call{Bot: "mira", Name: bottool.ListParticipants})

	assert.Equal(t, [][3]string{{"mira", "m1", bottool.ListParticipants}}, m.used, "a call with no task is in no conversation")
}
