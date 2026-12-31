package bottasks_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	interface8 "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottasks"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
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
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	mode, err := toolproxy.NewController(toolproxy.ControllerConfig{Sink: s, SigningKey: key})
	require.NoError(t, err)
	server := httptest.NewServer(mode.Surface())
	t.Cleanup(server.Close)
	token, _, err := mode.IssueOf(t.Context(), keeper, bottasks.Tool, "way", run)
	require.NoError(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{
			Endpoint: server.URL + interface8.ToolsPath + bottasks.Tool, HTTPClient: &http.Client{Transport: bearer(token)},
		}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	got, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	require.NoError(t, err)
	require.Len(t, got.Content, 1)
	text, ok := got.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	return text.Text, got.IsError
}

func TestService_AsksEachTokenForTheRunOfTheCallsWay(t *testing.T) {
	garam := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "{}", http.StatusNotFound) })
	d := &delegation{}
	s := serve(t, garam, both(), d, &clock{now: time.Now()})

	calledIn(t, s, "run-1")
	calledIn(t, s, "")

	took := d.exchanges()
	require.Len(t, took, 2)
	assert.Equal(t, []string{"run-1", ""}, []string{took[0].run, took[1].run})
}

func TestService_SaysThatTheRunHasEndedOrIsNotKnown(t *testing.T) {
	garam := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("garam was asked with no token") })
	for reason, want := range map[string]string{
		machinetoken.ReasonRunOver: "has ended, so nothing was done",
		machinetoken.ReasonNoRun:   "nothing was done: it works again from the next message",
	} {
		d := &delegation{err: &machinetoken.DelegationError{Status: http.StatusBadRequest, Code: "invalid_request", Reason: reason}}

		told, failed := calledIn(t, serve(t, garam, both(), d, &clock{now: time.Now()}), "run-1")

		assert.True(t, failed, reason)
		assert.Contains(t, told, want, reason)
	}
}

func TestService_TellsABotWhoseTokenWasOfAnotherRunThatItsRightStands(t *testing.T) {
	for reason, want := range map[string]string{
		machinetoken.ReasonRunOver: "Wait ten seconds and do it again",
		machinetoken.ReasonNoRun:   "it works again from the next message",
	} {
		garam := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"kind":"permission_denied","reason":%q,"detail":"permission denied"}`, reason)
		})

		told, failed := calledIn(t, serve(t, garam, both(), &delegation{}, &clock{now: time.Now()}), "run-1")

		assert.True(t, failed, reason)
		assert.Contains(t, told, want, reason)
		assert.Contains(t, told, "You are not refused the right to do it", reason)
		assert.NotContains(t, told, "permission denied", reason)
	}
}
