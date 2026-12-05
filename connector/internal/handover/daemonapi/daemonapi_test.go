package daemonapi_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/handover"
	"github.com/garamsh/garam/connector/internal/handover/daemonapi"
	"github.com/garamsh/garam/lib/errorx"
)

// serve answers a socket on which every request gets handler.
func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	// A socket's path is short, which t.TempDir's is not.
	dir, err := os.MkdirTemp("", "d")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	socket := filepath.Join(dir, "s")
	server := httptest.NewUnstartedServer(handler)
	require.NoError(t, server.Listener.Close())
	server.Listener, err = net.Listen("unix", socket)
	require.NoError(t, err)
	server.Start()
	t.Cleanup(server.Close)
	return socket
}

func TestList_ReportsAnUnsupportedReleaseApartFromADownDaemon(t *testing.T) {
	socket := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, err := io.WriteString(w,
			`{"versions":[{"version":"v1alpha1","specRelease":"1.4.0"}]}`)
		assert.NoError(t, err)
	})

	_, err := daemonapi.New(socket).List(context.Background())
	assert.ErrorIs(t, err, handover.ErrUnsupported)
	// VER-3 names both releases.
	assert.ErrorContains(t, err, "v1alpha1 1.4.0")
	assert.ErrorContains(t, err, "v1alpha1 0.1 or later")

	_, err = daemonapi.New(socket + ".gone").List(context.Background())
	require.Error(t, err)
	assert.NotErrorIs(t, err, handover.ErrUnsupported)
}

func TestReport_ReadsTheDaemonsStatus(t *testing.T) {
	cases := map[string]struct {
		status     int
		retryAfter string
		settled    bool
		wait       time.Duration
		kind       errorx.Kind
	}{
		"conflict":  {status: 409, settled: true},
		"gone":      {status: 404, settled: true},
		"throttled": {status: 429, retryAfter: "7", wait: 7 * time.Second},
		"unready":   {status: 503, wait: time.Second},
		"forbidden peer": {status: 403,
			kind: errorx.KindPermissionDenied},
		"broken": {status: 500, kind: errorx.KindUnavailable},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			socket := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_, err := io.WriteString(w, `{"versions":[`+
						`{"version":"v1alpha1","specRelease":"0.2.0"}]}`)
					assert.NoError(t, err)
					return
				}
				if c.retryAfter != "" {
					w.Header().Set("Retry-After", c.retryAfter)
				}
				w.WriteHeader(c.status)
			})

			err := daemonapi.New(socket).Report(context.Background(), "1",
				handover.Failed("why"))

			require.Error(t, err)
			assert.Equal(t, c.settled, errors.Is(err, handover.ErrSettled))
			var asked *handover.RetryAfterError
			if c.wait == 0 {
				assert.False(t, errors.As(err, &asked))
			} else if assert.ErrorAs(t, err, &asked) {
				assert.Equal(t, c.wait, asked.After)
			}
			if c.kind != errorx.KindUnknown {
				assert.True(t, errorx.IsKind(err, c.kind), err)
			}
		})
	}
}

func TestPut_ReadsARefusalByItsCode(t *testing.T) {
	cases := map[string]struct {
		status int
		want   error
	}{
		"unknown_binding":     {409, declaration.ErrUnbound},
		"owner_conflict":      {409, declaration.ErrHeld},
		"read_only":           {409, declaration.ErrHeld},
		"invalid_object":      {422, declaration.ErrInvalidObject},
		"namespace_mismatch":  {422, declaration.ErrNamespace},
		"precondition_failed": {412, declaration.ErrChanged},
	}
	for code, c := range cases {
		t.Run(code, func(t *testing.T) {
			socket := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_, err := io.WriteString(w, `{"versions":[`+
						`{"version":"v1alpha1","specRelease":"0.2.0"}]}`)
					assert.NoError(t, err)
					return
				}
				w.WriteHeader(c.status)
				_, err := io.WriteString(w,
					`{"error":"`+code+`","message":"m"}`)
				assert.NoError(t, err)
			})
			client := daemonapi.New(socket)

			_, err := client.Put(context.Background(), "Bot", "a", "",
				[]byte(`{}`))
			assert.ErrorIs(t, err, c.want)
			err = client.Delete(context.Background(), "garam", "Bot", "a",
				"1")
			assert.ErrorIs(t, err, c.want)
		})
	}
}
