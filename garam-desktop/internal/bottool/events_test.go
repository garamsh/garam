package bottool_test

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

func toolsOver(m *messages) bottool.Service {
	return bottool.NewService(m, participants{}, newDocuments(), newBoard(), bottool.Coworks{}, owned(), nil, never)
}

func TestCall_KeepsTheToolUseOfATask(t *testing.T) {
	m := &messages{}
	s := toolsOver(m)

	s.Call(t.Context(), bottool.Call{Bot: "mira", Task: "m1", Name: bottool.ListParticipants})
	s.Call(t.Context(), bottool.Call{Bot: "mira", Name: bottool.ListParticipants})

	assert.Equal(t, [][3]string{{"mira", "m1", bottool.ListParticipants}}, m.used, "a call with no task is in no conversation")
}

func TestCall_KeepsNoUseOfACallThatFailed(t *testing.T) {
	m := &messages{refuse: errors.New("denied")}
	s := toolsOver(m)

	unknown := s.Call(t.Context(), bottool.Call{Bot: "mira", Task: "m1", Name: "no_such_tool"})
	refused := s.Call(t.Context(), bottool.Call{Bot: "mira", Task: "m1", Name: bottool.SendChat, Arguments: []byte(`{"to":"noor","text":"hi"}`)})

	assert.True(t, unknown.Failed)
	assert.True(t, refused.Failed)
	assert.Empty(t, m.used)
}

func TestCall_AnswersAndLogsWhereTheUseIsNotKept(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	s := toolsOver(&messages{recordFails: errors.New("disk full")})

	answer := s.Call(t.Context(), bottool.Call{Bot: "mira", Task: "m1", Name: bottool.ListParticipants})

	assert.False(t, answer.Failed)
	assert.Contains(t, logged.String(), "the tool use was not kept")
	assert.Contains(t, logged.String(), "disk full")
}
