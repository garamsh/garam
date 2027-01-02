package guest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// execSleep asks g to run a command that ends only where it is told to, or at its timeout.
func execSleep(t *testing.T, g *helper) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(ExecRequest{Command: []string{"sleep", "60"}, Timeout: 5 * time.Second})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	g.exec(w, httptest.NewRequest(http.MethodPost, "/exec", strings.NewReader(string(body))))

	return w
}

func TestHelper_AStopAsACommandStartsReachesIt(t *testing.T) {
	g := &helper{cfg: serveConfig{workdir: t.TempDir()}, stopped: make(chan struct{})}
	g.afterStart = func() {
		go g.end(2 * time.Second)
		// Time for the stop to look at what runs, were it not held until the command is noted.
		time.Sleep(200 * time.Millisecond)
	}

	w := execSleep(t, g)

	var result ExecResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	assert.False(t, result.TimedOut, "the stop missed the command")
	assert.Equal(t, int32(128+syscall.SIGTERM), result.ExitCode)
	<-g.stopped
}

func TestHelper_NothingStartsOnceAStopHasBegun(t *testing.T) {
	g := &helper{cfg: serveConfig{workdir: t.TempDir()}, stopped: make(chan struct{})}
	g.end(0)

	w := execSleep(t, g)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), errStopping.Error())
}
