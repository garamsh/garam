package message_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func TestUseTool_AsksTheOwnerOnce(t *testing.T) {
	h := team(t)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 2)

	require.NoError(t, h.Grant(t.Context(), requests[0].ID))
	require.NoError(t, h.Decline(t.Context(), requests[1].ID))

	assert.NoError(t, h.UseTool(t.Context(), "mira", "web.fetch"))
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.Grant(t.Context(), requests[1].ID), message.ErrUnknown)
}

func TestDeclineAll_ClosesEveryRequestForTheResourceAlone(t *testing.T) {
	h := team(t)
	require.ErrorIs(t, h.UseTool(t.Context(), "mira", "github"), message.ErrNeedsGrant)
	require.ErrorIs(t, h.UseTool(t.Context(), "noor", "github"), message.ErrNeedsGrant)
	require.ErrorIs(t, h.UseTool(t.Context(), "mira", "linear"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 3)

	require.NoError(t, h.DeclineAll(t.Context(), permission.ActionToolCall, "github"))

	open, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, open, 1)
	assert.Equal(t, "linear", open[0].Resource)
	assert.ErrorIs(t, h.Grant(t.Context(), requests[0].ID), message.ErrUnknown)
	require.NoError(t, h.Grant(t.Context(), open[0].ID))
}

func TestUseSecret_AsksTheOwnerForTheSecretAlone(t *testing.T) {
	h := team(t)
	require.ErrorIs(t, h.UseSecret(t.Context(), "mira", "api-key"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, permission.ActionSecretUse, requests[0].Action)
	assert.Equal(t, "api-key", requests[0].Resource)

	require.NoError(t, h.Grant(t.Context(), requests[0].ID))

	assert.NoError(t, h.UseSecret(t.Context(), "mira", "api-key"))
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "api-key"), message.ErrNeedsGrant,
		"a secret's grant gives no connector of the same identifier")
}

// organizationDenies is a permission service whose organization denies
// every tool call, for the reason it gives.
type organizationDenies struct {
	message.Permission
	reason string
}

func (organizationDenies) Check(context.Context, string, permission.Action, string, permission.About) (permission.Answer, error) {
	return permission.AnswerDeny, nil
}

func (o organizationDenies) Denial(context.Context, string, permission.Action, string) (string, error) {
	return o.reason, nil
}

func TestUseTool_ADenialSaysWhyWhereTheOrganizationDenies(t *testing.T) {
	for _, c := range []struct{ reason, want string }{
		{"the organization acme denies this", `call "shell": the organization acme denies this`},
		{"", `call "shell"`},
	} {
		svc := message.NewService(nil, nil, organizationDenies{reason: c.reason}, nil, time.Now)
		err := svc.UseTool(t.Context(), "mira", "shell")
		require.ErrorIs(t, err, message.ErrDenied)
		assert.Contains(t, err.Error(), c.want)
		assert.Equal(t, c.reason != "", strings.Contains(err.Error(), "organization"))
	}
}

// TestReachInTask_WaitsAndCountsAsTheBotsMailWould holds that what a
// bot sends another in a task waits as its mail to them does, asks for
// no grant of its own, and is counted to one hourly limit with the
// mail that is no letter to a bot.
func TestReachInTask_WaitsAndCountsAsTheBotsMailWould(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	require.NoError(t, h.permissions.SetSettings(t.Context(), permission.Settings{MailsPerHour: 4, WakeDepth: 8, Wakes: 32}))

	held, err := h.ReachInTask(t.Context(), "mira", start.ID, "noor")
	require.NoError(t, err)
	assert.True(t, held)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	assert.Empty(t, requests, "the draft waits, and no lasting grant is asked for")
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	held, err = h.ReachInTask(t.Context(), "mira", start.ID, "noor")
	require.NoError(t, err)
	assert.False(t, held)
	held, err = h.ReachInTask(t.Context(), "mira", start.ID, participant.OwnerID)
	require.NoError(t, err)
	assert.False(t, held, "nothing holds a bot's word to its owner")
	_, err = h.ReachInTask(t.Context(), "mira", start.ID, "nobody")
	require.Error(t, err)

	_, err = h.act(t, start, message.KindMail, participant.OwnerID, "the fourth", "")
	require.NoError(t, err)
	_, err = h.act(t, start, message.KindMail, participant.OwnerID, "one too many", "")
	require.ErrorIs(t, err, message.ErrDenied, "tasks count to the mail's limit")
	_, err = h.ReachInTask(t.Context(), "mira", start.ID, "noor")
	require.ErrorIs(t, err, message.ErrDenied, "and the mail to the tasks'")
	theirs, err := h.ask(t, "noor", "start")
	require.NoError(t, err)
	_, err = h.ReachInTask(t.Context(), "noor", theirs.ID, participant.OwnerID)
	assert.NoError(t, err, "each bot has its own")
}

// [safety] A call that names no turn the bot has in hand reaches nobody:
// its marks would not be known.
func TestReachInTask_IsRefusedFromNoTurnInHand(t *testing.T) {
	h := team(t)
	_, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	for _, task := range []string{"", "another"} {
		_, err = h.ReachInTask(t.Context(), "mira", task, participant.OwnerID)
		assert.ErrorIs(t, err, message.ErrNoTask)
	}
}

// TestOwnersChat_IsOnlyWhatTheOwnerWroteThemselves holds that a chat
// the hub sent as the owner is not the owner asking, whatever sent it:
// a sender says so or it is not.
func TestOwnersChat_IsOnlyWhatTheOwnerWroteThemselves(t *testing.T) {
	h := team(t)
	chat := h.send(t, "give noor the report")
	h.deliver(t)
	owners, err := h.OwnersChat(t.Context(), "mira", chat.ID)
	require.NoError(t, err)
	assert.True(t, owners)

	_, err = h.OwnersChat(t.Context(), "noor", chat.ID)
	assert.ErrorIs(t, err, message.ErrNoTask, "the task of another bot")
	_, err = h.OwnersChat(t.Context(), "mira", "")
	assert.ErrorIs(t, err, message.ErrNoTask)

	for why, d := range map[string]message.Draft{
		"a sender that does not say": {},
		"an automation's firing":     {Automation: "daily", Own: true},
	} {
		h := team(t)
		d.Kind, d.Sender, d.Recipient, d.Body = message.KindChat, participant.OwnerID, "noor", "each morning"
		sent, err := h.Send(t.Context(), d)
		require.NoError(t, err)
		h.deliver(t)
		owners, err = h.OwnersChat(t.Context(), "noor", sent.ID)
		require.NoError(t, err)
		assert.False(t, owners, why)
	}
}
