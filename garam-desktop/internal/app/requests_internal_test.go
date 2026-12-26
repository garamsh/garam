package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// botsTasks is a bot's task in hand and those that wait.
type botsTasks struct {
	message.Repository
	running *message.Task
	waiting []message.Task
}

func (t botsTasks) Running(context.Context, string) (message.Task, bool, error) {
	if t.running == nil {
		return message.Task{}, false, nil
	}
	return *t.running, true, nil
}

func (t botsTasks) Waiting(context.Context, string) ([]message.Task, error) { return t.waiting, nil }

func TestRequestedTasks_HoldsWhileARequestFromOutsideHasNotEnded(t *testing.T) {
	chat := message.Task{}
	request := message.Task{Message: message.Message{Outside: "words"}}
	for name, c := range map[string]struct {
		tasks botsTasks
		want  bool
	}{
		"none":               {},
		"the owner's own":    {tasks: botsTasks{running: &chat, waiting: []message.Task{chat}}},
		"a request in hand":  {tasks: botsTasks{running: &request}, want: true},
		"a request in queue": {tasks: botsTasks{running: &chat, waiting: []message.Task{chat, request}}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := requestedTasks{messages: c.tasks}.Requested(t.Context(), "mira")
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

// keeping answers err to every registration kept.
type keeping struct {
	registeredbot.Repository
	err error
}

func (k keeping) Add(context.Context, registeredbot.Registration) error  { return k.err }
func (k keeping) Save(context.Context, registeredbot.Registration) error { return k.err }

func TestNoticedRegistrations_TellsOfEachThatWasKept(t *testing.T) {
	for _, err := range []error{nil, errors.New("not kept")} {
		told := 0
		kept := noticedRegistrations{Repository: keeping{err: err}, noticed: func() { told++ }}

		assert.Equal(t, err, kept.Add(t.Context(), registeredbot.Registration{}))
		assert.Equal(t, err, kept.Save(t.Context(), registeredbot.Registration{}))

		assert.Equal(t, err == nil, told == 2)
	}
}
