package bot_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// runOriginDriver gives one message with a file to an adapter of harness at release, and returns the
// task it was given.
func runOriginDriver(t *testing.T, harness, release string) agent.TaskRequest {
	t.Helper()
	p := startAdapter(t)
	p.harness = harness
	p.release.Store(&release)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "task-1"), "read the notes")
	files := &fileSources{byMessage: map[string][]hosting.MessageFile{"task-1": {
		{Name: "data.bin", Size: 3, Path: hosting.FilePath("task-1", "data.bin")},
	}}}
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(harness), Place: p, Files: files, Sleep: waits.sleep, Logger: logger,
		Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	given := p.tasksGiven()
	require.Len(t, given, 1)

	return given[0]
}

// A body is told who speaks, in the words it was given of a person before: the message and the note of
// its files as one. An adapter of before release 0.24.0 refuses the member, and another harness is
// given its task as before.
func TestDriver_NamesAnOriginToABodyThatKnowsTheMemberAlone(t *testing.T) {
	const note = "The message carries these files, put in your workspace:\n- /workspace/attachments/task-1/data.bin (3 bytes)"
	before := []agent.Input{{Text: "read the notes"}, {Text: note}}

	assert.Equal(t, []agent.Input{{Text: "read the notes\n\n" + note, Origin: agent.OriginPerson}},
		runOriginDriver(t, "adam", "0.24.0").Input)
	assert.Equal(t, before, runOriginDriver(t, "adam", "0.23.0").Input)
	assert.Equal(t, before, runOriginDriver(t, agentfake.Harness, "0.24.0").Input)
}

// While a connector is upgraded, a bot process of before may reach an adapter that refuses a task that
// names no origin. The person is told that the turn failed: their words are not dropped in silence.
func TestChatSource_AnswersATurnABodyRefusesForItNamesNoOrigin(t *testing.T) {
	g := startGaram(t)
	p := startAdapter(t)
	earlier := "0.23.0"
	p.harness = "adam"
	p.release.Store(&earlier)
	adapter := p.adapter
	p.adapter = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/tasks") {
			body, _ := io.ReadAll(r.Body)
			var task agent.TaskRequest
			if json.Unmarshal(body, &task) == nil && !task.NamesOrigin() {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(agent.ErrorBody{Error: agent.CodeInvalid, Message: "input origin is not named"})

				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		adapter.ServeHTTP(w, r)
	})
	runDriverOn(t, p, driverBot("adam"), chatBot(t, g, &logs{}), &sleeps{}, &logs{})

	g.chatPost(turn{id: "turn-1", sender: person, body: "ping", kind: "chat"})

	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 1 }, 10*time.Second, time.Millisecond)
	_, replies := g.chatRecord()
	assert.Equal(t, "The task ended failed without an answer.", replies["turn-1"])
}
