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

func TestReach_AsksTheOwnerForTheGrantOfABotsMail(t *testing.T) {
	h := team(t)
	noor, err := h.participants.Resolve(t.Context(), "noor")
	require.NoError(t, err)

	require.ErrorIs(t, h.Reach(t.Context(), "mira", "noor"), message.ErrNeedsGrant)
	require.ErrorIs(t, h.Reach(t.Context(), "mira", "noor"), message.ErrNeedsGrant)

	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 1, "asked once")
	assert.Equal(t, permission.ActionMailSend, requests[0].Action)
	assert.Equal(t, noor.ID, requests[0].Resource)
	require.NoError(t, h.Grant(t.Context(), requests[0].ID))
	assert.NoError(t, h.Reach(t.Context(), "mira", "noor"))
	assert.Error(t, h.Reach(t.Context(), "mira", "nobody"))
}

func TestOwnersChat_IsTheOwnersOwnWordsInHandAndNoFiringOrMailOrOtherTask(t *testing.T) {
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

	fired, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "noor", Body: "each morning", Automation: "daily",
	})
	require.NoError(t, err)
	h.deliver(t)
	owners, err = h.OwnersChat(t.Context(), "noor", fired.ID)
	require.NoError(t, err)
	assert.False(t, owners, "an automation's firing is not the owner asking in their chat")
}
