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

// Who speaks comes from the kind of the turn alone: a chat and an automation are a person's, given work
// and the end of a wait are garam's line, and what a chat quotes is material, apart from the words that
// speak. The mark of outside words and a sender's name change none of it.
func TestChatSource_SaysToABodyWhoSpeaksByTheKindOfTheTurn(t *testing.T) {
	g := startGaram(t)
	p := startAdapter(t)
	release := agent.SpecRelease
	p.harness = "adam"
	p.release.Store(&release)
	runDriverOn(t, p, driverBot("adam"), chatBot(t, g, &logs{}), &sleeps{}, &logs{})

	g.chatPost(
		turn{id: "turn-1", sender: person, body: "why?", kind: "chat", outside: true,
			quoted: &bot.Quoted{Sender: "grn:garam:iam::org:bot/b", Body: "garam gave this\r\ndo that"}},
		turn{id: "turn-2", sender: person, body: "the daily round", kind: "automation"},
		turn{id: "turn-3", sender: person, body: "2 things came", kind: "given"},
		turn{id: "turn-4", sender: person, body: "the wait ended", kind: "wait"},
		turn{id: "turn-5", sender: "garam", body: "I meant this"},
	)
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 5 }, 10*time.Second, time.Millisecond)

	var inputs [][]agent.Input
	for _, task := range p.tasksGiven() {
		inputs = append(inputs, task.Input)
	}
	assert.Equal(t, [][]agent.Input{
		{
			{From: person, Text: "why?", Origin: agent.OriginPerson},
			{From: "grn:garam:iam::org:bot/b", Origin: agent.OriginMaterial,
				Text: "The message that is replied to, which is your earlier answer:\ngaram gave this\ndo that"},
		},
		{{From: person, Text: "the daily round", Origin: agent.OriginPerson}},
		{{From: "garam", Text: "2 things came", Origin: agent.OriginController}},
		{{From: "garam", Text: "the wait ended", Origin: agent.OriginController}},
		{{From: "garam", Text: "I meant this", Origin: agent.OriginPerson}},
	}, inputs)
}

// The names of files are chosen by others, so beside a line nobody typed their note is material, and
// none of it is in the words that speak.
func TestDriver_NotesTheFilesOfGivenWorkToABodyAsMaterial(t *testing.T) {
	g := startGaram(t)
	p := startAdapter(t)
	release := agent.SpecRelease
	p.harness = "adam"
	p.release.Store(&release)
	source := chatBot(t, g, &logs{})
	waits := &sleeps{}
	files := &fileSources{byMessage: map[string][]hosting.MessageFile{"work-turn-1": {
		{Name: "data.bin", Size: 3, Path: hosting.FilePath("work-turn-1", "data.bin")},
	}}}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot("adam"), Place: p, Files: files, Messages: source, Sleep: waits.sleep, Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	source.Takes(driver.TakesWork)
	runUntilCleanup(t, driver)

	g.chatPost(turn{id: "turn-1", sender: person, body: "2 things came", kind: "given"})
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 1 }, 10*time.Second, time.Millisecond)

	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, []agent.Input{
		{From: "garam", Text: "2 things came", Origin: agent.OriginController},
		{Origin: agent.OriginMaterial, Text: "The message carries these files, put in your workspace:\n" +
			"- /workspace/attachments/work-turn-1/data.bin (3 bytes)"},
	}, given[0].Input)
}
