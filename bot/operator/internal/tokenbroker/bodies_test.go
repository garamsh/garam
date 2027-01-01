package tokenbroker_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/sluice/tokenapi/tokenv1"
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
	// asked are the boxes a token was asked for.
	asked []tokenbroker.Box
}

func (b *bodies) Grant(_ context.Context, box tokenbroker.Box, connection string) (tokenbroker.Grant, error) {
	b.asked = append(b.asked, box)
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

// boxRequest is the gateway's request for the token connection of container, of mira's body.
func boxRequest(container, connection string) *tokenv1.IssueTokenRequest {
	return &tokenv1.IssueTokenRequest{Connection: connection, Workspace: &tokenv1.Workspace{
		Id:        "c-" + container,
		Container: &tokenv1.Container{PodUid: "body-uid", Name: container, Namespace: "bodies", Pod: "workspace-1"},
	}}
}

// boxToken asks for the token of container as gatewayPod, and answers how long it is given for.
func (h *harness) boxToken(t *testing.T, container, connection string, at *clock) time.Duration {
	t.Helper()
	got, err := h.issue(t, gatewayToken, boxRequest(container, connection))
	require.NoError(t, err)
	assert.Equal(t, accessToken+"-"+container, got.GetAccessToken())
	assert.Equal(t, []string{host}, got.GetHosts())
	assert.Equal(t, authorization+" Bearer", got.GetHeader().GetName()+" "+got.GetHeader().GetScheme())
	return got.GetExpiresAt().AsTime().Sub(at.now()).Round(time.Second)
}

func TestIssueToken_AsksForTheContainerTheGatewayNames(t *testing.T) {
	b := &bodies{}
	h, at := inRun(t, withBodies(b))

	h.boxToken(t, "tools-0", toolConnection, at)

	assert.Equal(t, []tokenbroker.Box{{
		PodUID: "body-uid", Container: "tools-0", Namespace: "bodies", Pod: "workspace-1", Node: gatewayNode,
	}}, b.asked)
	assert.Empty(t, h.garam.asked(), "garam is asked for no container's token")
}

func TestIssueToken_RefusesAContainerThatIsNotNamedWholeAndAlone(t *testing.T) {
	for name, change := range map[string]func(*tokenv1.IssueTokenRequest){
		"a Sandbox beside it": func(r *tokenv1.IssueTokenRequest) { r.Workspace.Sandbox = request().GetWorkspace().GetSandbox() },
		"a Sandbox beside an empty one": func(r *tokenv1.IssueTokenRequest) {
			r.Workspace.Sandbox, r.Workspace.Container = request().GetWorkspace().GetSandbox(), &tokenv1.Container{}
		},
		"an empty Sandbox beside it": func(r *tokenv1.IssueTokenRequest) { r.Workspace.Sandbox = &tokenv1.Sandbox{} },
		"no Pod's uid":               func(r *tokenv1.IssueTokenRequest) { r.Workspace.Container.PodUid = "" },
		"no name":                    func(r *tokenv1.IssueTokenRequest) { r.Workspace.Container.Name = "" },
		"no namespace":               func(r *tokenv1.IssueTokenRequest) { r.Workspace.Container.Namespace = "" },
		"no Pod":                     func(r *tokenv1.IssueTokenRequest) { r.Workspace.Container.Pod = "" },
		"a principal":                func(r *tokenv1.IssueTokenRequest) { r.Principal = principal },
		"no workspace's id":          func(r *tokenv1.IssueTokenRequest) { r.Workspace.Id = "" },
	} {
		t.Run(name, func(t *testing.T) {
			b := &bodies{}
			h := newHarness(t, withBodies(b))
			req := boxRequest("tools-0", toolConnection)
			change(req)

			_, err := h.issue(t, gatewayToken, req)

			assert.Equal(t, codes.InvalidArgument, status.Code(err), err)
			assert.Empty(t, b.asked)
			assert.Empty(t, h.garam.asked())
		})
	}
}

func TestIssueToken_LogsWhoseContainerIsRefusedAndNoOtherText(t *testing.T) {
	h := newHarness(t, withBodies(&bodies{err: tokenbroker.ErrNotGranted}))
	malformed := boxRequest("tools-0", toolConnection)
	malformed.Principal = principal
	_, err := h.issue(t, gatewayToken, malformed)
	require.Error(t, err)
	assert.Contains(t, h.logged(), `"namespace":"bodies","pod":"workspace-1"`)

	for _, change := range []func(*tokenv1.IssueTokenRequest){func(*tokenv1.IssueTokenRequest) {}, func(r *tokenv1.IssueTokenRequest) { r.Principal = principal }} {
		strange := boxRequest("Some Text", toolConnection)
		strange.Workspace.Container.Namespace, strange.Workspace.Container.Pod = "Some Text", strings.Repeat("a", 254)
		change(strange)
		_, err = h.issue(t, gatewayToken, strange)
		require.Error(t, err)
	}
	assert.NotContains(t, h.logged(), "Some Text")
	assert.NotContains(t, h.logged(), strings.Repeat("a", 254))
}

func TestIssueToken_GivesAContainersTokenToNoOneButTheGateway(t *testing.T) {
	b := &bodies{}
	h := newHarness(t, withBodies(b))
	for _, token := range []string{"", otherToken} {
		_, err := h.issue(t, token, boxRequest("tools-0", toolConnection))

		assert.Equal(t, codes.Unauthenticated, status.Code(err), err)
	}
	assert.Empty(t, b.asked)
}

func TestIssueToken_AsksNoBodiesForASandbox(t *testing.T) {
	b := &bodies{}
	h := newHarness(t, withBodies(b))

	got, err := h.issue(t, gatewayToken, request())

	require.NoError(t, err)
	assert.Equal(t, accessToken, got.GetAccessToken())
	assert.Empty(t, b.asked)
}

func TestIssueToken_KeepsARunsTokenTenSecondsAtMostAndTheComputersItsLife(t *testing.T) {
	h, at := inRun(t, withBodies(&bodies{}))
	assert.Equal(t, 10*time.Second, h.boxToken(t, "tools-0", toolConnection, at), "a gateway that cannot be told")
	h.follow(t, gatewayToken)

	assert.Equal(t, 10*time.Second, h.boxToken(t, "tools-0", toolConnection, at))
	assert.Equal(t, tokenLife, h.boxToken(t, "computer", nodeConnection, at))
	assert.NotContains(t, h.logged(), accessToken)
}

func TestIssueToken_TheNextWayWaitsForEachContainerThatTookARunsToken(t *testing.T) {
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
	assert.Equal(t, 10*time.Second, h.waits(t), "one has not answered")
	answer(t, stream, second)
	h.settles(t)
}

func TestIssueToken_ARunThatEndsWhileItsTokenIsMadeHasItDropped(t *testing.T) {
	b := &bodies{}
	h, at := inRun(t, withBodies(b))
	stream, _ := h.follow(t, gatewayToken)
	b.issuing = func() { h.broker.Discard(botUID) }

	h.boxToken(t, "tools-0", toolConnection, at)

	assert.Equal(t, "c-tools-0", word(t, stream).GetWorkspace().GetId())
}

func TestIssueToken_AnswersEachRefusalByItsCode(t *testing.T) {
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

			_, err := h.issue(t, gatewayToken, boxRequest("tools-0", toolConnection))

			assert.Equal(t, test.code, status.Code(err))
			assert.NotContains(t, err.Error(), "secret words")
			h.broker.Discard(botUID)
			h.settles(t)
		})
	}
}
