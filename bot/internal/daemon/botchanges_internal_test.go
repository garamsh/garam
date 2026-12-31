package daemon

import (
	"bytes"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// callerOf is a provider that tells every caller to be the Bot of one identity.
type callerOf struct {
	opened
	identity string
}

func (c callerOf) CallerBot(net.Conn) (string, bool) { return c.identity, c.identity != "" }

func TestBotChanges_NamesTheFieldsAndKeepsNoValue(t *testing.T) {
	_, _, _, kept := turnedOff(t)

	putBot(t, kept, "ada", `,"labels":{"a-secret-key":"a-secret-value"}`, `"harness":"claude-code","auth":"apiKey","model":"a-secret-model"`, "")

	lines, err := kept.BotChanges("ada")
	require.NoError(t, err)
	// Made, given its key by turnedOff, and changed here.
	require.Len(t, lines, 3)
	assert.Equal(t, v1alpha1.BotChangeChanged, lines[0].Change)
	assert.Equal(t, []string{"metadata.labels", "spec.agent.model"}, lines[0].Fields)
	path := filepath.Join(kept.opts.StateDir, botChangesFile)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "a-secret")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestBotChanges_NamesTheBotWhoseRunAskedAndNoneItCannotTell(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	putBot(t, kept, "kai", "", `"harness":"claude-code","auth":"apiKey"`, "")
	conn, other := net.Pipe()
	defer func() { _, _ = conn.Close(), other.Close() }()
	uid := 1000
	put := func(role string) {
		t.Helper()
		_, _, err := kept.PutObject(v1alpha1.KindBot, "kai", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"kai"},`+
			`"spec":{"persona":{"role":"`+role+`"},"agent":{"harness":"claude-code","auth":"apiKey"},`+
			`"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`), Precondition{}, Actor{Account: &uid, Conn: conn})
		require.NoError(t, err)
	}

	kept.SetOpenRuns([]OpenRuns{callerOf{identity: place.uid}})
	put("Reviewer")
	kept.SetOpenRuns([]OpenRuns{callerOf{}})
	put("Tester")

	lines, err := kept.BotChanges("kai")
	require.NoError(t, err)
	require.Len(t, lines, 3)
	assert.Empty(t, lines[0].ByBot)
	assert.Equal(t, "ada", lines[1].ByBot)
	assert.Equal(t, &uid, lines[1].UID)
}

func TestBotChanges_AreReadAgainAfterARestart(t *testing.T) {
	_, _, _, kept := turnedOff(t)

	again := &service{opts: kept.opts, log: kept.log}

	lines, err := again.BotChanges("ada")
	require.NoError(t, err)
	require.Len(t, lines, 2)
	assert.Equal(t, v1alpha1.BotChangeCreated, lines[1].Change)
}

func TestAddChange(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	uid := 1000
	changed := func(bot, field string, at time.Duration) v1alpha1.BotChange {
		return v1alpha1.BotChange{Bot: bot, Change: v1alpha1.BotChangeChanged, Fields: []string{field}, Owner: "cluster", UID: &uid, At: start.Add(at), Count: 1}
	}

	t.Run("a repeat within ten minutes of the last joins its line", func(t *testing.T) {
		lines := addChange(nil, changed("ada", "spec.a", 0))
		lines = addChange(lines, changed("ada", "spec.b", time.Minute))
		lines = addChange(lines, changed("ada", "spec.a", 9*time.Minute))
		lines = addChange(lines, changed("ada", "spec.a", 18*time.Minute))

		require.Len(t, lines, 2)
		assert.Equal(t, 3, lines[1].Count)
		assert.Equal(t, start, *lines[1].Since)
		assert.Equal(t, start.Add(18*time.Minute), lines[1].At)
		assert.Len(t, addChange(lines, changed("ada", "spec.a", 28*time.Minute)), 3)
		byBot := changed("ada", "spec.a", 19*time.Minute)
		byBot.ByBot = "kai"
		assert.Len(t, addChange(lines, byBot), 3, "another subject's")
	})

	t.Run("one bot's lines push out no other's", func(t *testing.T) {
		lines := addChange(nil, changed("kai", "spec.a", 0))
		for i := range botChangesKept + 5 {
			lines = addChange(lines, changed("ada", "spec."+strconv.Itoa(i), time.Minute))
		}

		require.Len(t, lines, botChangesKept+1)
		assert.Equal(t, "kai", lines[0].Bot)
		assert.Equal(t, []string{"spec.5"}, lines[1].Fields)
	})

	t.Run("the lines of deletes are no more than their number", func(t *testing.T) {
		var lines []v1alpha1.BotChange
		for i := range botDeletedLines + 3 {
			lines = addChange(lines, v1alpha1.BotChange{Bot: strconv.Itoa(i), Change: v1alpha1.BotChangeDeleted, At: start, Count: 1})
		}

		require.Len(t, lines, botDeletedLines)
		assert.Equal(t, "3", lines[0].Bot)
	})

	t.Run("a delete leaves one line, which goes after ninety days", func(t *testing.T) {
		lines := addChange(nil, changed("ada", "spec.a", 0))
		lines = addChange(lines, v1alpha1.BotChange{Bot: "ada", Change: v1alpha1.BotChangeDeleted, At: start.Add(time.Hour), Count: 1})

		require.Len(t, lines, 1)
		assert.Equal(t, v1alpha1.BotChangeDeleted, lines[0].Change)
		assert.Len(t, addChange(lines, changed("kai", "spec.a", botDeletedKept)), 2)
		assert.Len(t, addChange(lines, changed("kai", "spec.a", botDeletedKept+time.Hour)), 1)
	})
}

// A Bot that deletes itself is named, though the delete forgets its identity.
func TestBotChanges_NamesTheBotThatDeletedItself(t *testing.T) {
	_, place, _, kept := turnedOff(t)
	conn, other := net.Pipe()
	defer func() { _, _ = conn.Close(), other.Close() }()
	kept.SetOpenRuns([]OpenRuns{callerOf{identity: place.uid}})

	require.NoError(t, kept.DeleteObject(v1alpha1.KindBot, "ada", "cluster", Precondition{}, Actor{Conn: conn}))

	lines, err := kept.BotChanges("ada")
	require.NoError(t, err)
	require.Len(t, lines, 1)
	assert.Equal(t, "ada", lines[0].ByBot)
}

func TestBotChanges_NamesAClassThatAloneChanged(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	put := func(class string) {
		t.Helper()
		_, _, err := kept.PutObject(v1alpha1.KindBot, "kai", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"kai"},`+
			`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code","auth":"apiKey"},`+
			`"workspaces":[{"name":"main","template":{"class":"`+class+`","lifetime":"Bot"}}]}}`), Precondition{})
		require.NoError(t, err)
	}

	put("container")
	put("standard")

	lines, err := kept.BotChanges("kai")
	require.NoError(t, err)
	require.Len(t, lines, 2)
	assert.Equal(t, []string{"spec.workspaces"}, lines[0].Fields)
}

func TestBotChanges_KeepADamagedRecordBesideTheNewOne(t *testing.T) {
	_, _, _, kept := turnedOff(t)
	path := filepath.Join(kept.opts.StateDir, botChangesFile)
	whole, err := os.ReadFile(path)
	require.NoError(t, err)
	damaged := append(whole, "not a line\n"...)
	require.NoError(t, os.WriteFile(path, damaged, 0o600))
	var log bytes.Buffer
	again := &service{opts: kept.opts, log: slog.New(slog.NewTextHandler(&log, nil))}

	lines, err := again.BotChanges("ada")
	require.NoError(t, err)
	assert.Len(t, lines, 2)
	beside, err := os.ReadFile(filepath.Join(kept.opts.StateDir, botChangesBroken))
	require.NoError(t, err)
	assert.Equal(t, damaged, beside)
	assert.Contains(t, log.String(), "lines=1")
	assert.NotContains(t, log.String(), "not a line")
}
