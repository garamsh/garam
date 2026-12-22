package bottoken_test

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
)

func TestServe_ServesWhatIsRelayedApartUnderTheSameCertificate(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := start(t, func(c *bottoken.Config) {
		c.RelayListener = listener
		c.Relayed = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "relayed") })
	})
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+net.JoinHostPort(connectorHost, port)+"/x", nil)
	require.NoError(t, err)
	// A port nothing serves answers no handshake.
	client := *s.client
	client.Timeout = 10 * time.Second
	answer, err := client.Do(request)
	require.NoError(t, err)
	body, err := io.ReadAll(answer.Body)
	require.NoError(t, answer.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, "relayed", string(body))

	s.url = s.url[:len(s.url)-len(bottoken.Path)] + "/x"
	request, err = http.NewRequestWithContext(t.Context(), http.MethodGet, s.url, nil)
	require.NoError(t, err)
	answer, err = s.client.Do(request)
	require.NoError(t, err)
	require.NoError(t, answer.Body.Close())
	assert.Equal(t, http.StatusNotFound, answer.StatusCode, "the processes' port serves nothing relayed")
}
