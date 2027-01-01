package mcp_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refusing is a server that answers a tool call with answer and passes
// everything else to a real one.
func refusing(t *testing.T, answer func(w http.ResponseWriter, id json.RawMessage)) string {
	t.Helper()
	real, err := url.Parse(serve(t, "").URL)
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(real)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(body, &message) == nil && message.Method == "tools/call" {
			answer(w, message.ID)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestCall_SaysWhichFailuresRanNoTool(t *testing.T) {
	status := func(code int) func(http.ResponseWriter, json.RawMessage) {
		return func(w http.ResponseWriter, _ json.RawMessage) { w.WriteHeader(code) }
	}
	rpc := func(code string) func(http.ResponseWriter, json.RawMessage) {
		return func(w http.ResponseWriter, id json.RawMessage) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(id)+`,"error":{"code":`+code+`,"message":"no"}}`)
		}
	}
	for name, c := range map[string]struct {
		answer  func(http.ResponseWriter, json.RawMessage)
		notSent bool
	}{
		"422":            {status(http.StatusUnprocessableEntity), true},
		"429":            {status(http.StatusTooManyRequests), true},
		"401":            {status(http.StatusUnauthorized), true},
		"409":            {status(http.StatusConflict), false},
		"500":            {status(http.StatusInternalServerError), false},
		"invalid params": {rpc("-32602"), true},
		"internal error": {rpc("-32603"), false},
	} {
		t.Run(name, func(t *testing.T) {
			server := refusing(t, c.answer)

			_, err := mcp.New().Call(t.Context(), server, "", connectors.Call{Tool: "echo"})

			require.Error(t, err)
			assert.Equal(t, c.notSent, errors.Is(err, connectors.ErrNotSent), err)
		})
	}
}

func TestCall_AServerThatCannotBeReachedWasSentNothing(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	s.Close()

	_, err := mcp.New().Call(t.Context(), s.URL, "", connectors.Call{Tool: "echo"})

	require.ErrorIs(t, err, connectors.ErrNotSent)
}

// A server may refuse the end of a session that its call did not.
func TestCall_ARefusedEndOfASessionIsNoRefusalOfTheCall(t *testing.T) {
	real, err := url.Parse(serve(t, "").URL)
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(real)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(`"tools/call"`)) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)

	_, err = mcp.New().Call(t.Context(), s.URL, "", connectors.Call{Tool: "echo"})

	require.Error(t, err)
	assert.NotErrorIs(t, err, connectors.ErrSignInAgain)
}

func TestCall_AnswersNoServerThatAsksForMore(t *testing.T) {
	var sends int
	server := refusing(t, func(w http.ResponseWriter, id json.RawMessage) {
		sends++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(id)+
			`,"result":{"resultType":"input_required","requestState":"next","content":[]}}`)
	})

	_, err := mcp.New().Call(t.Context(), server, "", connectors.Call{Tool: "echo"})

	require.Error(t, err)
	assert.NotErrorIs(t, err, connectors.ErrNotSent)
	assert.Equal(t, 1, sends)
}
