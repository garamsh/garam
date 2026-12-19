package livechannel_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
	"github.com/garamsh/garam/bot/operator/internal/livechannel"
)

func TestChannel_CarriesATerminalBothWaysAtOnce(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		flusher.Flush()
		lines := bufio.NewScanner(r.Body)
		for lines.Scan() {
			_, _ = w.Write(append([]byte("echo "), append(lines.Bytes(), '\n')...))
			flusher.Flush()
		}
	}
	peer := h.run()

	input, typing := io.Pipe()
	resp := call(t, peer, http.MethodPost, miraMain, "terminal", nil, input)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	output := bufio.NewReader(resp.Body)
	for _, line := range []string{`{"data":"bHM="}`, `{"data":"cHdk"}`} {
		_, err := typing.Write([]byte(line + "\n"))
		require.NoError(t, err)
		got, err := output.ReadString('\n')
		require.NoError(t, err)
		assert.Equal(t, "echo "+line+"\n", got, "each line is answered before the next is sent")
	}
	require.NoError(t, typing.Close())
	_, err := output.ReadString('\n')
	assert.ErrorIs(t, err, io.EOF, "the answer ends once the input does and the node ends it")

	calls := h.calls()
	require.Len(t, calls, 1)
	assert.Equal(t, "/v1/namespaces/"+sandboxNS+"/sandboxes/"+h.sandboxName()+"/terminal", calls[0].URL.Path)
	assert.Equal(t, http.MethodPost, calls[0].Method)
}

func TestChannel_ReadsAFileWithTheCallsQueryAndTheConnectorsCredentialAlone(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Node-Detail", "kept from garam")
		_, _ = w.Write([]byte("hello"))
	}
	peer := h.run()

	req, err := http.NewRequest(http.MethodGet, miraMain.URL("file", url.Values{queryPath: {"/home/bot/a.txt"},
		"other": {"dropped"}}).String(), nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer garams-own")
	req.Header.Set("Cookie", "session=person")
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "hello", string(body))
	assert.Equal(t, "application/octet-stream", resp.Header.Get("Content-Type"))
	assert.Empty(t, resp.Header.Get("X-Node-Detail"), "an answer passes only the headers its call names")
	calls := h.calls()
	require.Len(t, calls, 1)
	assert.Equal(t, url.Values{queryPath: {"/home/bot/a.txt"}}, calls[0].URL.Query(), "only the call's query passes")
	assert.Equal(t, "Bearer "+nodeToken, calls[0].Header.Get("Authorization"), "the connector's own credential")
	assert.Empty(t, calls[0].Header.Get("Cookie"), "no header the call does not name passes")
	assert.Equal(t, "application/octet-stream", calls[0].Header.Get("Accept"))
}

func TestChannel_Wakes(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"state":"Running"}`))
	}
	peer := h.run()

	resp := call(t, peer, http.MethodPost, miraMain, "wake", nil, nil)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"state":"Running"}`, string(body))
	calls := h.calls()
	require.Len(t, calls, 1)
	assert.Equal(t, "/v1/namespaces/"+sandboxNS+"/sandboxes/"+h.sandboxName()+"/wake", calls[0].URL.Path)
}

func TestChannel_OpensAgainAfterItEnds(t *testing.T) {
	h := newHarness(t)
	first := h.run()
	require.NoError(t, first.Close())

	second := h.peer()
	resp := call(t, second, http.MethodPost, miraMain, "pause", nil, nil)

	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "a call goes through the channel opened again")
	assert.Equal(t, int32(2), h.opened.Load())
}

func TestChannel_OpensAgainUnderAFreshTokenAfterA401(t *testing.T) {
	h := newHarness(t)
	h.refuseNext.Store(1)
	peer := h.run()

	resp := call(t, peer, http.MethodPost, miraMain, "wake", nil, nil)

	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, int32(1), h.invalidated.Load(), "the refused token is dropped once (AUTH-3)")
}

func TestChannel_WaitsTheRetryAfterOfAThrottledOpening(t *testing.T) {
	h := newHarness(t)
	h.throttleNext.Store(1)
	h.run()

	assert.Equal(t, 7*time.Second, <-h.waits, "the channel is opened again after the Retry-After (T-6)")
}

func TestChannel_RefusesAWorkspaceThatIsNotTheConnectorsOwn(t *testing.T) {
	h := newHarness(t)
	other := livechannel.AppliedBot{Namespace: "game-team", Name: "rin", UID: "uid-rin"}
	// A Sandbox at mira's name whose labels name another Bot is not mira's.
	forged := h.sandbox(other, attachment, h.node.URL)
	name, _ := h.sandboxNameOf(mira, "forged")
	forged.SetName(name)
	h.sandboxes[name] = forged
	peer := h.run()

	for _, tc := range []struct {
		name      string
		workspace v1alpha2.Workspace
	}{
		{"a bot no declaration held names", v1alpha2.Workspace{Bot: "bot-rin", Attachment: attachment}},
		{"an attachment with no workspace", v1alpha2.Workspace{Bot: botID, Attachment: "scratch"}},
		{"a Sandbox whose labels name another Bot", v1alpha2.Workspace{Bot: botID, Attachment: "forged"}},
		{"a name no path may carry", v1alpha2.Workspace{Bot: "Bot_Mira", Attachment: attachment}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := call(t, peer, http.MethodPost, tc.workspace, "terminal", nil, strings.NewReader("{}\n"))
			assertProblem(t, resp, v1alpha2.ProblemUnknownWorkspace, http.StatusNotFound)
		})
	}
	assert.Empty(t, h.calls(), "no call reached a node API")

	// The control: mira's own workspace, through the same channel and fake node, is served.
	resp := call(t, peer, http.MethodPost, miraMain, "wake", nil, nil)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "the fake node answers 204")
	assert.Len(t, h.calls(), 1, "the connector's own workspace reached its node")
}

func TestChannel_RefusesACallNotInItsTable(t *testing.T) {
	h := newHarness(t)
	peer := h.run()

	for _, tc := range []struct{ method, suffix string }{
		{http.MethodPost, "exec"},
		{http.MethodPost, "restart"},
		{http.MethodPost, "file"},
		{http.MethodGet, "../../../api/v1/secrets"},
	} {
		resp := call(t, peer, tc.method, miraMain, tc.suffix, nil, nil)
		assertProblem(t, resp, v1alpha2.ProblemUnknownCall, http.StatusNotFound)
	}
	assert.Empty(t, h.calls(), "no call reached a node API")

	// The control: a call of the table on the same workspace is served.
	resp := call(t, peer, http.MethodGet, miraMain, "file", url.Values{queryPath: {"/a"}}, nil)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "the fake node answers 204")
	assert.Len(t, h.calls(), 1, "a call of the table reached the node")
}

func TestChannel_PassesThePortProxysHeadersButNotGaramsCredential(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-App", "answered")
		_, _ = w.Write([]byte("page"))
	}
	peer := h.run()

	req, err := http.NewRequest(http.MethodGet, miraMain.URL("ports/8080/proxy/index.html", url.Values{"q": {"1"}}).String(), nil)
	require.NoError(t, err)
	req.Header.Set("X-Requested", "kept")
	req.Header.Set("Authorization", "Bearer garams-own")
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, "answered", resp.Header.Get("X-App"))
	calls := h.calls()
	require.Len(t, calls, 1)
	assert.Equal(t, "/v1/namespaces/"+sandboxNS+"/sandboxes/"+h.sandboxName()+"/ports/8080/proxy/index.html",
		calls[0].URL.Path)
	assert.Equal(t, "1", calls[0].URL.Query().Get("q"))
	assert.Equal(t, "kept", calls[0].Header.Get("X-Requested"))
	assert.Equal(t, "Bearer "+nodeToken, calls[0].Header.Get("Authorization"))
}

func TestChannel_AnswersAWorkspaceWithNoNodeEndpointYetUnreachable(t *testing.T) {
	h := newHarness(t)
	h.sandbox(mira, attachment, "")
	peer := h.run()

	resp := call(t, peer, http.MethodPost, miraMain, "wake", nil, nil)

	assertProblem(t, resp, v1alpha2.ProblemWorkspaceUnreachable, http.StatusServiceUnavailable)
	assert.Equal(t, "1", resp.Header.Get("Retry-After"))
}

func TestRun_GoesOnOpeningTheChannelUntilItsContextEnds(t *testing.T) {
	var dials atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- livechannel.Run(ctx, livechannel.Config{
			Dial: func(context.Context, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.New("garam is not reached")
			},
			Token:      func(context.Context) (string, error) { return clusterToken, nil },
			Invalidate: func(string) {},
			Handler:    http.NotFoundHandler(),
			Sleep: func(ctx context.Context, _ time.Duration) error {
				time.Sleep(time.Millisecond)
				return ctx.Err()
			},
		})
	}()

	require.Eventually(t, func() bool { return dials.Load() >= 3 }, eventually, tick)
	select {
	case err := <-done:
		t.Fatalf("Run returned while its context was live: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(eventually):
		t.Fatal("Run did not return at its context's end")
	}
}

// assertProblem asserts resp is the client's own problem name with status.
func assertProblem(t *testing.T, resp *http.Response, name v1alpha2.ProblemName, status int) {
	t.Helper()
	assert.Equal(t, status, resp.StatusCode)
	assert.Equal(t, v1alpha2.ProblemContentType, resp.Header.Get("Content-Type"))
	var problem v1alpha2.Problem
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&problem))
	assert.Equal(t, name.TypeURI(), problem.Type)
}
