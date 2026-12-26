package daemon_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool/daemon"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// confined says one bot is a confined Bot of owner's, and refuses its
// calls where refuses is set.
type confined struct {
	bot, owner string
	refuses    bool
	calls      []string
}

func (c *confined) Admit(_ context.Context, bot, task, name string) (string, bool, error) {
	if bot != c.bot {
		return "", false, nil
	}
	c.calls = append(c.calls, task+" "+name)
	if c.refuses {
		return "", true, errors.New("this tool is not one this work may call")
	}
	return c.owner, true, nil
}

func TestServer_AConfinedBotsCallIsMadeAsItsOwnersBot(t *testing.T) {
	h := placeHub(t, "mira", "ada", "noor")
	require.NoError(t, h.permissions.Grant(t.Context(), permission.Grant{
		Principal: "mira", Action: permission.ActionMailSend, Resource: "noor",
	}))
	held := &confined{bot: "ada", owner: "mira"}
	h.opts = []daemon.Option{daemon.WithOutside(held)}
	h.run(t, 0)
	start := h.ask(t, "mira", "mail noor")
	h.ask(t, "ada", "hello")

	// The daemon's call carries the message a Bot has in hand: the confined
	// one has mira's.
	h.hand(t, "ada", start.ID)

	_, _ = sent(t, h.call(t, "ada", bottool.SendMail, map[string]string{"to": "noor", "text": "hi"}))

	inbox, err := h.messages.Inbox(t.Context(), "noor")
	require.NoError(t, err)
	require.Len(t, inbox, 1)
	assert.Equal(t, "mira", inbox[0].Sender)
	assert.Equal(t, []string{start.ID + " " + bottool.SendMail}, held.calls)
}

func TestServer_AConfinedBotsRefusedCallReachesNoTool(t *testing.T) {
	h := placeHub(t, "ada", "noor")
	h.opts = []daemon.Option{daemon.WithOutside(&confined{bot: "ada", owner: "noor", refuses: true})}
	h.run(t, 0)
	h.ask(t, "ada", "hello")

	answer := h.call(t, "ada", bottool.SendMail, map[string]string{"to": "noor", "text": "hi"})

	assert.True(t, answer.IsError)
	assert.Equal(t, "this tool is not one this work may call", text(t, answer))
	inbox, err := h.messages.Inbox(t.Context(), "noor")
	require.NoError(t, err)
	assert.Empty(t, inbox)
}
