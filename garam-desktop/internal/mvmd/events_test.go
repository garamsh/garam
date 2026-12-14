package mvmd_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/garam-desktop/internal/mvmd"
	mvmdsqlite "github.com/garamsh/garam/garam-desktop/internal/mvmd/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// eventLog answers GET .../events as a Machine API whose log holds
// pages, each after the cursor that keys it, and answers 410 for the
// cursor expired.
type eventLog struct {
	mu      sync.Mutex
	pages   map[string]any
	expired string
	asked   []string
}

// serveEvents serves log over TLS asking for a client certificate, and
// points pc's Host at it.
func serveEvents(t *testing.T, pc *setUp, log *eventLog) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != machineapi.PathPrefix+"events" || len(r.TLS.PeerCertificates) == 0 {
			http.NotFound(rw, r)
			return
		}
		since := r.URL.Query().Get("since")
		log.mu.Lock()
		log.asked = append(log.asked, since)
		page, ok := log.pages[since]
		expired := since != "" && since == log.expired
		log.mu.Unlock()
		switch {
		case expired:
			writeJSON(rw, http.StatusGone, machineapi.ErrorBody{Error: "cursor expired", Code: machineapi.CodeCursorExpired})
		case !ok:
			writeJSON(rw, http.StatusOK, map[string]any{"events": []any{}, "cursor": since})
		default:
			writeJSON(rw, http.StatusOK, page)
		}
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pc.host.MachineAPI = srv.URL
	writePEM(t, pc.host.CA, "CERTIFICATE", srv.Certificate().Raw)
	require.NoError(t, pc.repository.Put(t.Context(), pc.host))
}

// Read answers the LLM gateway's usage and limit events of the log as
// the caller, under either name of their type, and skips every other.
func TestEvents_ReadsTheLLMGatewaysUsageAndLimitEvents(t *testing.T) {
	pc := newSetUp(t)
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	serveEvents(t, &pc, &eventLog{pages: map[string]any{"": map[string]any{
		"cursor": "c3",
		"events": []map[string]any{
			{"type": "status", "machine": "m1", "id": "e1", "status": "running", "time": at},
			{
				"type": "machine.llm-usage", "machine": "m1", "id": "e2", "time": at, "binding": "g1", "model": "claude-opus",
				"requests": 3, "inputTokens": 120, "outputTokens": 45, "refused": 1,
			},
			{"type": "llm-limit", "machine": "m1", "id": "e3", "time": at, "binding": "g1", "model": "claude-opus", "limit": "tokensPerDay"},
		},
	}}})

	page, err := mvmd.NewEvents(pc.repository).Read(t.Context(), "")
	require.NoError(t, err)
	assert.Equal(t, mvmd.EventPage{Cursor: "c3", More: true, Events: []secret.UsageEvent{
		{ID: "e2", Machine: "m1", At: at, Binding: "g1", Model: "claude-opus", Requests: 3, InputTokens: 120, OutputTokens: 45, Refused: 1},
		{ID: "e3", Machine: "m1", At: at, Binding: "g1", Model: "claude-opus", Reached: true, Limit: "tokensPerDay"},
	}}, page)

	page, err = mvmd.NewEvents(pc.repository).Read(t.Context(), "c3")
	require.NoError(t, err)
	assert.Equal(t, mvmd.EventPage{Cursor: "c3", Events: []secret.UsageEvent{}}, page, "nothing after the last cursor")
}

// A cursor the log no longer keeps is ErrCursorExpired.
func TestEvents_AnswersAnExpiredCursor(t *testing.T) {
	pc := newSetUp(t)
	serveEvents(t, &pc, &eventLog{expired: "old"})
	_, err := mvmd.NewEvents(pc.repository).Read(t.Context(), "old")
	require.ErrorIs(t, err, mvmd.ErrCursorExpired)
}

// A PC that does not run mvmd for garam reads nothing.
func TestEvents_ReadsNothingWhereThePCDoesNotRunMvmd(t *testing.T) {
	page, err := mvmd.NewEvents(mvmdsqlite.New(openDB(t))).Read(t.Context(), "c1")
	require.NoError(t, err)
	assert.Equal(t, mvmd.EventPage{Cursor: "c1"}, page)
}
