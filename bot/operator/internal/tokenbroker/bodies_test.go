package tokenbroker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
)

const (
	toolConnection = "tool"
	nodeConnection = "node-api"
)

// bodies grants each container of a body the token named after it, a tool's of the Bot's run.
type bodies struct {
	err, issueErr error
	// issuing is called as a token is made.
	issuing func()
}

func (b *bodies) Grant(_ context.Context, box tokenbroker.Box, connection string) (tokenbroker.Grant, error) {
	if b.err != nil {
		return tokenbroker.Grant{}, b.err
	}
	return tokenbroker.Grant{
		Bot: botUID, OfRun: connection == toolConnection, Hosts: []string{host},
		Issue: func(context.Context) (string, time.Duration, error) {
			if b.issuing != nil {
				b.issuing()
			}
			return accessToken + "-" + box.Container, tokenLife, b.issueErr
		},
	}, nil
}

func withBodies(b tokenbroker.Bodies) func(*tokenbroker.Config) {
	return func(c *tokenbroker.Config) { c.Bodies = b }
}

// boxToken asks for the token of container as gatewayPod, and answers how long it is given for.
func (h *harness) boxToken(t *testing.T, container, connection string, at *clock) time.Duration {
	t.Helper()
	got, err := h.broker.IssueToBox(t.Context(), tokenbroker.Box{PodUID: "body-uid", Container: container},
		connection, gatewayPod, "c-"+container)
	require.NoError(t, err)
	assert.Equal(t, accessToken+"-"+container, got.GetAccessToken())
	assert.Equal(t, []string{host}, got.GetHosts())
	assert.Equal(t, authorization+" Bearer", got.GetHeader().GetName()+" "+got.GetHeader().GetScheme())
	return got.GetExpiresAt().AsTime().Sub(at.now()).Round(time.Second)
}

func TestIssueToBox_KeepsARunsTokenAMinuteAtMostAndTheComputersItsLife(t *testing.T) {
	h, at := inRun(t, withBodies(&bodies{}))
	assert.Equal(t, 10*time.Second, h.boxToken(t, "tools-0", toolConnection, at), "a gateway that cannot be told")
	h.follow(t, gatewayToken)

	assert.Equal(t, time.Minute, h.boxToken(t, "tools-0", toolConnection, at))
	assert.Equal(t, tokenLife, h.boxToken(t, "computer", nodeConnection, at))
	assert.NotContains(t, h.logged(), accessToken)
}

func TestIssueToBox_TheNextWayWaitsForEachContainerThatTookARunsToken(t *testing.T) {
	h, at := inRun(t, withBodies(&bodies{}))
	stream, _ := h.follow(t, gatewayToken)
	h.boxToken(t, "tools-0", toolConnection, at)
	h.boxToken(t, "tools-1", toolConnection, at)
	h.boxToken(t, "computer", nodeConnection, at)

	h.broker.Discard(botUID)

	first, second := word(t, stream), word(t, stream)
	assert.ElementsMatch(t, []string{"c-tools-0", "c-tools-1"},
		[]string{first.GetWorkspace().GetId(), second.GetWorkspace().GetId()}, "the computer's is of no run")
	answer(t, stream, first)
	assert.Equal(t, 40*time.Second, h.waits(t), "one has not answered")
	answer(t, stream, second)
	h.settles(t)
}

func TestIssueToBox_ARunThatEndsWhileItsTokenIsMadeHasItDropped(t *testing.T) {
	b := &bodies{}
	h, at := inRun(t, withBodies(b))
	stream, _ := h.follow(t, gatewayToken)
	b.issuing = func() { h.broker.Discard(botUID) }

	h.boxToken(t, "tools-0", toolConnection, at)

	assert.Equal(t, "c-tools-0", word(t, stream).GetWorkspace().GetId())
}

func TestIssueToBox_AnswersEachRefusalByItsCode(t *testing.T) {
	for name, test := range map[string]struct {
		bodies tokenbroker.Bodies
		code   codes.Code
	}{
		"a connector without bodies":    {nil, codes.PermissionDenied},
		"a box with no such token":      {&bodies{err: tokenbroker.ErrNotGranted}, codes.PermissionDenied},
		"a box that cannot be read now": {&bodies{err: errors.New("secret words")}, codes.Unavailable},
		"a right that is lost":          {&bodies{issueErr: tokenbroker.ErrNotGranted}, codes.PermissionDenied},
		"no run":                        {&bodies{issueErr: tokenbroker.ErrNoRun}, codes.Unavailable},
		"an issuer that is away":        {&bodies{issueErr: errors.New("secret words")}, codes.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, withBodies(test.bodies))

			_, err := h.broker.IssueToBox(t.Context(), tokenbroker.Box{Container: "tools-0"}, toolConnection, gatewayPod, "c-1")

			assert.Equal(t, test.code, status.Code(err))
			assert.NotContains(t, err.Error(), "secret words")
			h.broker.Discard(botUID)
			h.settles(t)
		})
	}
}
