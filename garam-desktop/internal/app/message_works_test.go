package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/botaccess"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// workReads is a hub of one chat whose works are read.
type workReads struct{ message.Service }

func (workReads) Chat(context.Context, string) (message.Chat, error) {
	return message.Chat{}, message.ErrUnknownChat
}

func (workReads) Conversation(context.Context, string, string) ([]message.Entry, error) {
	return nil, nil
}

func (workReads) ChatWorks(context.Context, string) ([]message.Work, error) { return nil, nil }

func (workReads) WorkSteps(context.Context, string) ([]message.Step, error) { return nil, nil }

func (workReads) StopWork(context.Context, string) error { return nil }

func (workReads) WorkBot(context.Context, string) (string, error) { return "mira", nil }

type oneBot struct{ participant.Service }

func (oneBot) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Kind: participant.KindBot}, nil
}

type opens struct {
	botaccess.Service
	count int
}

func (o *opens) Open(context.Context, botaccess.Request) (botaccess.Opened, error) {
	o.count++
	return botaccess.Opened{}, nil
}

func TestMessageService_ReadingTheWorksOfAnOpenChatIsNoOpenOfItsOwn(t *testing.T) {
	access := &opens{}
	screen := app.NewAccessedMessageService(workReads{}, app.Opens{Access: access, Participants: oneBot{}})
	_, err := screen.Conversation(t.Context(), "mira")
	require.NoError(t, err)

	for range 3 {
		_, err = screen.ChatWorks(t.Context(), "mira")
		require.NoError(t, err)
		_, err = screen.WorkSteps(t.Context(), "m1")
		require.NoError(t, err)
	}
	assert.Equal(t, 1, access.count)

	require.NoError(t, screen.StopWork(t.Context(), "m1"))
	assert.Equal(t, 2, access.count, "a stop is in the record")
}

func TestMessageService_ReadsNoStepsOfAChatThatWasNotOpened(t *testing.T) {
	access := &opens{}
	screen := app.NewAccessedMessageService(workReads{}, app.Opens{Access: access, Participants: oneBot{}})

	_, err := screen.WorkSteps(t.Context(), "m1")

	require.ErrorIs(t, err, app.ErrChatNotOpened)
	assert.Zero(t, access.count)
}
