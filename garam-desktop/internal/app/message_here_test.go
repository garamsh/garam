package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// drafting keeps the drafts it was asked to send.
type drafting struct {
	message.Service
	drafts []message.Draft
}

func (d *drafting) Send(_ context.Context, draft message.Draft) (message.Message, error) {
	d.drafts = append(d.drafts, draft)
	return message.Message{}, nil
}

// The app's chat is what says that the owner gave a message here: the
// other screens that send as the owner do not.
func TestMessageService_OnlyTheChatSaysThatAMessageWasGivenHere(t *testing.T) {
	ctx := t.Context()
	sent := &drafting{}
	chats := app.NewMessageService(sent)
	passed := app.PassedOn(chats)
	for name, tc := range map[string]struct {
		send func() (message.Message, error)
		here bool
	}{
		"the chat":            {func() (message.Message, error) { return chats.SendMessage(ctx, "mira", "hi", "") }, true},
		"the chat with files": {func() (message.Message, error) { return chats.SendMessageWithFiles(ctx, "mira", "hi", "", nil) }, true},
		"words passed on":     {func() (message.Message, error) { return passed.SendMessage(ctx, "mira", "hi", "") }, false},
		"a file passed on":    {func() (message.Message, error) { return passed.SendMessageWithFiles(ctx, "mira", "hi", "", nil) }, false},
		"check tasks now":     {func() (message.Message, error) { return chats.CheckTasks(ctx, "mira", "check") }, false},
		"mail":                {func() (message.Message, error) { return chats.SendMail(ctx, "mira", "hi", "") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			sent.drafts = nil

			_, err := tc.send()

			require.NoError(t, err)
			require.Len(t, sent.drafts, 1)
			assert.Equal(t, tc.here, sent.drafts[0].Here && sent.drafts[0].Kind == message.KindChat)
		})
	}
}
