package bottasks_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// aWay names a way a test opens, runEnded is what a bot is told of a run that is over, and aCall is a call garam made.
const (
	aWay     = "way"
	runEnded = "the work this belongs to has ended"
	aCall    = "c-1"
)

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// calledIn is what list_tasks is told in a way of run, through the surface a workspace's call comes by.
func calledIn(t *testing.T, s *bottasks.Service, run string) (string, bool) {
	t.Helper()
	return calledBy(t, s, aWay, run, "list_tasks", map[string]any{})
}

// calledBy is what the tool name is told in the way way of run, or by a token of no way where way is empty.
func calledBy(t *testing.T, s *bottasks.Service, way, run, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	got, err := opened(t, s, way, run).CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	require.NoError(t, err)
	require.Len(t, got.Content, 1)
	text, ok := got.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text, got.IsError
}

// opened is keeper's engine at its tools in the way way of run, or by a token of no way where way is empty.
func opened(t *testing.T, s *bottasks.Service, way, run string) *mcp.ClientSession {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: s, SigningKey: key})
	require.NoError(t, err)
	server := httptest.NewServer(mode.Surface())
	t.Cleanup(server.Close)
	issue := func() (string, time.Duration, error) { return mode.Issue(t.Context(), keeper, bottasks.Tool) }
	if way != "" {
		issue = func() (string, time.Duration, error) {
			return mode.IssueOf(t.Context(), keeper, bottasks.Tool, way, run)
		}
	}
	token, _, err := issue()
	require.NoError(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{
			Endpoint: server.URL + interface8.ToolsPath + bottasks.Tool, HTTPClient: &http.Client{Transport: bearer(token)},
		}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestService_AsksEachTokenForTheRunOfTheCallsWay(t *testing.T) {
	garam := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "{}", http.StatusNotFound) })
	d := &delegation{}
	s := serve(t, garam, both(), d, &clock{now: time.Now()})

	calledIn(t, s, "run-1")
	calledIn(t, s, "")

	// The tools of connections are listed in a run, and asked for before the call.
	took := d.exchanges()
	require.Len(t, took, 3)
	assert.Equal(t, []string{"run-1", "run-1", ""}, []string{took[0].run, took[1].run, took[2].run})
}

func TestService_SaysThatTheRunHasEndedOrIsNotKnown(t *testing.T) {
	garam := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("garam was asked with no token") })
	for reason, want := range map[string]string{
		machinetoken.ReasonRunOver: runEnded,
		machinetoken.ReasonNoRun:   "it works again from the next message",
	} {
		d := &delegation{err: &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_request", Reason: reason}}

		told, failed := calledIn(t, serve(t, garam, both(), d, &clock{now: time.Now()}), "run-1")

		assert.True(t, failed, reason)
		assert.Contains(t, told, want, reason)
	}
}

// refusing answers every route as garam does a token whose run it refuses.
func refusing(reason string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprintf(w, `{"kind":"permission_denied","reason":%q,"detail":"permission denied"}`, reason)
	})
}

func TestService_TellsABotWhoseCallIsRefusedForItsRunThatItsRightStands(t *testing.T) {
	for name, test := range map[string]struct{ reason, way, want string }{
		"the run ended":   {machinetoken.ReasonRunOver, aWay, runEnded},
		"a way of no run": {machinetoken.ReasonNoRun, aWay, "it works again from the next message"},
		"no way":          {machinetoken.ReasonNoRun, "", "Tell whoever runs this cluster"},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, refusing(test.reason), both(), &delegation{}, &clock{now: time.Now()})

			told, failed := calledBy(t, s, test.way, "", "list_tasks", map[string]any{})

			assert.True(t, failed)
			assert.Contains(t, told, test.want)
			assert.Contains(t, told, "You are not refused the right to do it")
			assert.NotContains(t, told, "permission denied")
			assert.NotContains(t, told, "ten seconds")
			assert.Equal(t, name == "a way of no run", strings.Contains(told, "next message"))
		})
	}
}

// garam gives a call that names no run a token where it asks for sendScope alone, the token of the bot's
// process, and refuses it at the routes of messages.
func TestService_AsksAnewForEachMessageCallOfNoRunAndTellsWhatGaramSaysOfIt(t *testing.T) {
	d := &delegation{}
	s := serve(t, refusing(machinetoken.ReasonNoRun), both(), d, &clock{now: time.Now()})
	mail := map[string]any{"to": otherGRN, "text": "hi"}
	calls := []struct {
		name      string
		arguments map[string]any
	}{
		{hubtool.SendMail, mail},
		{hubtool.SendMail, mail},
		{hubtool.SendChat, map[string]any{"to": kim, "text": "hi"}},
		{hubtool.ListInbox, map[string]any{}},
	}

	for _, c := range calls {
		told, failed := calledBy(t, s, aWay, "", c.name, c.arguments)
		assert.True(t, failed, c.name)
		assert.Contains(t, told, "garam cannot tell which message this belongs to", c.name)
	}

	took := d.exchanges()
	require.Len(t, took, len(calls), "no call goes by the token of another")
	for _, one := range took {
		assert.Empty(t, one.run)
		assert.Equal(t, []string{sendScope}, one.scope)
	}
}

// A connection of the organization's is used in no run that garam does not say stands, whatever token the run still
// has. A bot's own tools are garam's to judge.
func TestService_UsesAConnectionInARunThatStandsAlone(t *testing.T) {
	garam := notes(reply{200, callDoneIs})
	garam.read = reply{200, callDoneIs}
	server := httptest.NewServer(garam)
	t.Cleanup(server.Close)
	var (
		asked  []string
		stands = true
	)
	s, err := bottasks.NewService(bottasks.Config{
		Bots: both(), Delegation: &delegation{}, Garam: server.URL, HTTP: server.Client(),
		Stands: func(_ context.Context, uid, run string) bool {
			asked = append(asked, uid+" "+run)
			return stands
		},
	})
	require.NoError(t, err)
	uses := map[string]map[string]any{searchTool: {"q": "a"}, hubtool.ReadConnectionCall: {"id": aCall}}
	for name, arguments := range uses {
		said, failed := calledBy(t, s, aWay, "run-1", name, arguments)
		assert.False(t, failed, said)
	}
	assert.Equal(t, []string{keeper.UID + " run-1", keeper.UID + " run-1"}, asked)
	took := len(garam.took)

	stands = false
	for name, arguments := range uses {
		said, failed := calledBy(t, s, aWay, "run-1", name, arguments)
		assert.True(t, failed, name)
		assert.Contains(t, said, runEnded, name)
	}
	assert.Len(t, garam.took, took, "garam is sent nothing")
	asked = nil
	calledIn(t, s, "run-1")
	assert.Empty(t, asked)
}
