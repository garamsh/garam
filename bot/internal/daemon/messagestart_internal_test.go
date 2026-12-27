package daemon

import (
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

func TestMessageStart_AMessageAnswersWhenItsTaskBeganAndKeepsTheFirstStart(t *testing.T) {
	s, _, _, now, _ := accountPlace(t)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(s.opts.StateDir), "mira"))
	require.NoError(t, records.Create("m1", *now))

	waiting, err := s.Message("mira", "m1")
	require.NoError(t, err)
	assert.Nil(t, waiting.StartedAt, "a message whose task has not begun has no start")

	startTask(t, s, "mira", "m1")
	began := *now
	got, err := s.Message("mira", "m1")
	require.NoError(t, err)
	require.NotNil(t, got.StartedAt)
	assert.True(t, got.StartedAt.Equal(began), "the start is when the host reported the task")

	// The task runs again after a later report: the first start stays.
	*now = now.Add(time.Hour)
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-again", hosting.Task{Summary: "review", Message: "m1"}))
	got, err = s.Message("mira", "m1")
	require.NoError(t, err)
	require.NotNil(t, got.StartedAt)
	assert.True(t, got.StartedAt.Equal(began), "MSG-11 keeps the first start")
}

func TestMessageStart_ATaskOfNoMessageOrOfOneNotHeldKeepsNothing(t *testing.T) {
	s, _, _, _, _ := accountPlace(t)
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-a", hosting.Task{Summary: "review"}))
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-b", hosting.Task{Summary: "review", Message: "stray"}))
	_, err := s.Message("mira", "stray")
	assert.ErrorIs(t, err, ErrNotFound, "a start makes no record of a message no one gave")
}

func TestStopMessage_ForgetsTheVariablesOfAMessageItEnds(t *testing.T) {
	s, _, _, _, _ := accountPlace(t)
	_, err := s.GiveMessage("mira", "m1", v1alpha1.NewMessage{Content: "review", Environment: map[string]string{"TOKEN": "value"}})
	require.NoError(t, err)
	require.NotEmpty(t, s.environments)

	_, err = s.StopMessage("mira", "m1")

	require.NoError(t, err)
	assert.Empty(t, s.environments)
}
