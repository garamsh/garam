package bot_test

import (
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// adapterConnector is a connector whose workspace has the adapter of p at its interface 2 port.
type adapterConnector struct {
	trustingConnector
	p *adapterPlace
}

func (c *adapterConnector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, access.DialSuffix) {
		c.trustingConnector.ServeHTTP(w, r)
		if token, ok := writtenFiles(&c.trustingConnector)[agent.TokenPath]; ok {
			c.p.mu.Lock()
			c.p.token = token
			c.p.mu.Unlock()
		}
		return
	}
	adapter, err := net.Dial("tcp", c.p.server.Listener.Addr().String())
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer func() { _ = adapter.Close() }()
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: "+access.DialProtocol+"\r\n\r\n")
	go func() {
		defer func() { _ = adapter.Close() }()
		_, _ = io.Copy(adapter, buffered)
	}()
	_, _ = io.Copy(conn, adapter)
}

// runWithAnInbox runs a process of one Bot on p, whose tasks are the files of inbox, and answers how to end it as
// SIGTERM does.
func runWithAnInbox(t *testing.T, p *adapterPlace, inbox string, wait time.Duration) (stop func() error) {
	t.Helper()
	server := httptest.NewTLSServer(&adapterConnector{p: p})
	t.Cleanup(server.Close)
	f := newFiles(t)
	writeFile(t, f.bot, strings.Replace(miraWithAWorkspace, "claude-code", agentfake.Harness, 1))
	trust, credential := f.bot+".crt", f.bot+".credential"
	writeFile(t, trust, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})))
	writeFile(t, credential, "a credential the stand-in does not check")
	o := options(f)
	o.ConnectorURL, o.ConnectorTrustFile, o.WorkspaceCredentialFile = server.URL, trust, credential
	o.InboxDir, o.TaskWait = inbox, wait
	stop = runInBackground(t, o)
	require.Eventually(t, func() bool {
		if _, err := os.Stat(f.status); err != nil {
			return false
		}
		status := readStatus(t, f.status)
		return status.Workspace != nil && !status.Workspace.TokensWrittenAt.IsZero() && status.Session.State == agent.SessionIdle
	}, 10*time.Second, 5*time.Millisecond, "the bot waits for a message")
	return stop
}

// ending ends the process and has its end come on the channel answered.
func ending(stop func() error) <-chan error {
	ended := make(chan error, 1)
	go func() { ended <- stop() }()
	return ended
}

// soon is the process's end, which is to come well before any longer wait of these tests.
func soon(t *testing.T, ended <-chan error) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the process goes on")
		return nil
	}
}

func give(t *testing.T, inbox, id, text string) {
	t.Helper()
	staged := filepath.Join(t.TempDir(), id)
	writeFile(t, staged, text)
	require.NoError(t, os.Rename(staged, filepath.Join(inbox, id)))
}

func waiting(t *testing.T, inbox string) []string {
	t.Helper()
	entries, err := os.ReadDir(inbox)
	require.NoError(t, err)
	var ids []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".") {
			ids = append(ids, entry.Name())
		}
	}
	return ids
}

// A process told to end lets its task in hand end and takes no other: a message that comes meanwhile stays for the
// next process (bot ADR 0154).
func TestRun_EndsOnceItsTaskInHandHasEndedAndTakesNoOther(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	stop := runWithAnInbox(t, p, inbox, time.Minute)
	give(t, inbox, "1", agentfake.HoldText)
	require.Eventually(t, taskRunning(p, "1"), 10*time.Second, 5*time.Millisecond)

	ended := ending(stop)
	give(t, inbox, "2", "waits for the next process")
	assert.Never(t, func() bool { return len(ended) > 0 }, 300*time.Millisecond, 10*time.Millisecond, "the task in hand goes on")
	stopTask(t, p, "1")

	require.NoError(t, soon(t, ended), "its task has ended")
	assert.Equal(t, []string{"2"}, waiting(t, inbox), "the ended task's message is done with, and the other waits")
	assert.False(t, taskRunning(p, "2")())

	next := runWithAnInbox(t, p, inbox, time.Minute)
	require.Eventually(t, func() bool { return len(waiting(t, inbox)) == 0 }, 10*time.Second, 5*time.Millisecond,
		"the next process takes it")
	require.NoError(t, soon(t, ending(next)))
}

// A task that goes on for longer than the process may wait is left to run, and its message stays in the inbox.
func TestRun_LeavesATaskThatOutlastsItsWait(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	stop := runWithAnInbox(t, p, inbox, 200*time.Millisecond)
	give(t, inbox, "1", agentfake.HoldText)
	require.Eventually(t, taskRunning(p, "1"), 10*time.Second, 5*time.Millisecond)

	require.NoError(t, soon(t, ending(stop)), "its wait is over")
	assert.Equal(t, []string{"1"}, waiting(t, inbox))
	assert.True(t, taskRunning(p, "1")())
}

// A process with no task in hand ends at once, whatever it may wait.
func TestRun_EndsAtOnceWithNoTaskInHand(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	stop := runWithAnInbox(t, p, inbox, time.Hour)
	give(t, inbox, "1", "hello")
	require.Eventually(t, func() bool { return len(waiting(t, inbox)) == 0 }, 10*time.Second, 5*time.Millisecond, "the task ends")

	require.NoError(t, soon(t, ending(stop)), "it waits for no task")
}
