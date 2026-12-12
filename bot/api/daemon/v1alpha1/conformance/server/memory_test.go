//go:build conformance

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// since070 skips a test of release 0.7.0 against a daemon that serves an earlier one.
func since070(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 7) {
				t.Skipf("the daemon serves %s %s, before 0.7.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

const (
	memoryEdit   = `{"file":"MEMORY.md","line":1,"was":"- a line","text":"- another"}`
	memoryForget = `{"file":"MEMORY.md","line":1,"was":"- a line"}`
)

// memoryAreTheOwnersAlone holds MEM-4: an admitted peer that is not the place owner's is refused each
// memory route, while the owner's account is answered.
func memoryAreTheOwnersAlone(t *testing.T) {
	var controller struct {
		Socket string `json:"socket"`
		Owner  int    `json:"owner"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	assert.NotEqual(t, os.Getuid(), controller.Owner)
	bot := unique("memory")
	putBot(t, bot, "")
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/objects/Bot/" + bot + "/memory", ""},
		{http.MethodGet, "/objects/Bot/" + bot + "/memory/topic.md", ""},
		{http.MethodPost, "/objects/Bot/" + bot + "/memory/edit", memoryEdit},
		{http.MethodPost, "/objects/Bot/" + bot + "/memory/forget", memoryForget},
	} {
		got := do(t, controller.Socket, route.method, v1alpha1.Prefix+route.path, []byte(route.body))
		assert.Equal(t, http.StatusForbidden, got.status, "MEM-4: %s %s: %s", route.method, route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrMemoryForbidden, got.code, "MEM-4: %s", route.path)
	}
	// Control: the owner is not refused as a peer that is not one is.
	owner := api(t, http.MethodGet, "/objects/Bot/"+bot+"/memory", nil)
	assert.NotEqual(t, http.StatusForbidden, owner.status, owner.raw)
}

// memoryRefusals holds MEM-1 and MEM-2's refusals, MEM-5's and MEM-6's request rules: a Bot the place
// does not hold is not found, a request that names no file of memory/ or no line is invalid, and a Bot
// whose home the daemon cannot read says so. A daemon that gives the Bot a home answers 200 or one of
// the home's refusals instead of no_home, and the rules of the request hold first.
func memoryRefusals(t *testing.T) {
	bot := unique("memory")
	putBot(t, bot, "")
	missing := api(t, http.MethodGet, "/objects/Bot/"+unique("missing")+"/memory", nil)
	assert.Equal(t, http.StatusNotFound, missing.status, missing.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.code)

	for _, topic := range []string{"notes", "notes.txt", ".hidden.md", "a..b.md"} {
		got := api(t, http.MethodGet, "/objects/Bot/"+bot+"/memory/"+topic, nil)
		assert.Equal(t, http.StatusBadRequest, got.status, "MEM-2: %s: %s", topic, got.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, got.code, "MEM-2: %s", topic)
	}
	for name, edit := range map[string]string{
		"a file that is no memory file": `{"file":"../x.md","line":1,"was":"a","text":"b"}`,
		"line 0":                        `{"file":"MEMORY.md","line":0,"was":"a","text":"b"}`,
		"no was":                        `{"file":"MEMORY.md","line":1,"text":"b"}`,
		"an edit with two lines":        `{"file":"MEMORY.md","line":1,"was":"a","text":"b\nc"}`,
		"an edit with no text":          `{"file":"MEMORY.md","line":1,"was":"a"}`,
		"a text too long":               `{"file":"MEMORY.md","line":1,"was":"a","text":"` + longLine() + `"}`,
		"a body that is not JSON":       `not json`,
	} {
		got := api(t, http.MethodPost, "/objects/Bot/"+bot+"/memory/edit", []byte(edit))
		assert.Equal(t, http.StatusBadRequest, got.status, "MEM-5: %s: %s", name, got.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, got.code, "MEM-5: %s", name)
	}
	withText := api(t, http.MethodPost, "/objects/Bot/"+bot+"/memory/forget", []byte(`{"file":"MEMORY.md","line":1,"was":"a","text":"b"}`))
	assert.Equal(t, http.StatusBadRequest, withText.status, "MEM-6: %s", withText.raw)
	assert.Equal(t, v1alpha1.ErrInvalidRequest, withText.code, "MEM-6")

	// A Bot of a place that links no workspace provider has no home.
	home := api(t, http.MethodGet, "/objects/Bot/"+bot+"/memory", nil)
	if home.status != http.StatusOK {
		assert.Contains(t, []string{v1alpha1.ErrNoHome, v1alpha1.ErrWorkspaceStopped}, home.code, "MEM-1: %s", home.raw)
	}
}

func longLine() string {
	b := make([]byte, v1alpha1.MaxMemoryLine+1)
	for i := range b {
		b[i] = 'x'
	}
	return string(b)
}

// memoryHome places a Bot whose first workspace is of the Bot lifetime, and has the fixture give it a
// home holding files (MEM-1), the files the Bot would have written.
func memoryHome(t *testing.T, files map[string]string) string {
	t.Helper()
	class := api(t, http.MethodPut, "/objects/WorkspaceClass/standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"container","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`))
	require.Contains(t, []int{http.StatusOK, http.StatusCreated}, class.status, class.raw)
	name := unique("memory")
	put := api(t, http.MethodPut, "/objects/Bot/"+name, []byte(fmt.Sprintf(
		`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":%q},"spec":{"persona":{"role":"Helper"},`+
			`"agent":{"harness":"claude-code"},"workspaces":[{"name":"main","template":{"class":"standard","lifetime":"Bot"}}]}}`, name)))
	require.Equal(t, http.StatusCreated, put.status, put.raw)
	for file, content := range files {
		runFile(t, []byte(content), "memory", "put", name, file)
	}
	return name
}

// memoryOf is what the owner reads of file.
func memoryOf(t *testing.T, bot, file string) answer {
	t.Helper()
	path := "/objects/Bot/" + bot + "/memory"
	if file != v1alpha1.MemoryIndex {
		path += "/" + file
	}
	return api(t, http.MethodGet, path, nil)
}

func memoryChange(t *testing.T, bot, route, body string) answer {
	t.Helper()
	return api(t, http.MethodPost, "/objects/Bot/"+bot+"/memory/"+route, []byte(body))
}

// memoryReadsAndChanges holds MEM-1, MEM-2, MEM-5 and MEM-6 over a Bot with a home: the owner reads the
// index and a topic, replaces a line, forgets one, and a change to a line that is not what it read
// answers memory_changed and writes nothing.
func memoryReadsAndChanges(t *testing.T) {
	bot := memoryHome(t, map[string]string{"MEMORY.md": "- a line\n- travel (memory/travel.md)\n", "travel.md": "Lisbon\nPorto\n"})

	index := memoryOf(t, bot, "MEMORY.md")
	require.Equal(t, http.StatusOK, index.status, "MEM-2: %s", index.raw)
	var file v1alpha1.MemoryFile
	index.unmarshal(t, &file)
	assert.Equal(t, v1alpha1.MemoryFile{File: "MEMORY.md", Content: "- a line\n- travel (memory/travel.md)\n"}, file, "MEM-2")
	topic := memoryOf(t, bot, "travel.md")
	require.Equal(t, http.StatusOK, topic.status, "MEM-2: %s", topic.raw)
	topic.unmarshal(t, &file)
	assert.Equal(t, v1alpha1.MemoryFile{File: "travel.md", Content: "Lisbon\nPorto\n"}, file, "MEM-2")
	missing := memoryOf(t, bot, "gone.md")
	assert.Equal(t, http.StatusNotFound, missing.status, "MEM-2: %s", missing.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, missing.code, "MEM-2")

	edit := memoryChange(t, bot, "edit", memoryEdit)
	assert.Equal(t, http.StatusNoContent, edit.status, "MEM-5: %s", edit.raw)
	changed := memoryOf(t, bot, "MEMORY.md")
	changed.unmarshal(t, &file)
	assert.Equal(t, "- another\n- travel (memory/travel.md)\n", file.Content, "MEM-5: the line is replaced and the rest kept")

	stale := memoryChange(t, bot, "edit", memoryEdit)
	assert.Equal(t, http.StatusConflict, stale.status, "MEM-5: %s", stale.raw)
	assert.Equal(t, v1alpha1.ErrMemoryChanged, stale.code, "MEM-5: a line that is not what the client read")
	past := memoryChange(t, bot, "forget", `{"file":"MEMORY.md","line":9,"was":"- another"}`)
	assert.Equal(t, http.StatusConflict, past.status, "MEM-5: %s", past.raw)
	assert.Equal(t, v1alpha1.ErrMemoryChanged, past.code, "MEM-5: a line the file does not have")
	unchanged := memoryOf(t, bot, "MEMORY.md")
	unchanged.unmarshal(t, &file)
	assert.Equal(t, "- another\n- travel (memory/travel.md)\n", file.Content, "MEM-5: a refused change writes nothing")

	forget := memoryChange(t, bot, "forget", `{"file":"travel.md","line":1,"was":"Lisbon"}`)
	assert.Equal(t, http.StatusNoContent, forget.status, "MEM-6: %s", forget.raw)
	forgot := memoryOf(t, bot, "travel.md")
	forgot.unmarshal(t, &file)
	assert.Equal(t, "Porto\n", file.Content, "MEM-6")
	nofile := memoryChange(t, bot, "forget", `{"file":"gone.md","line":1,"was":"a"}`)
	assert.Equal(t, http.StatusNotFound, nofile.status, "MEM-5: %s", nofile.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, nofile.code, "MEM-5")
}

// memoryHoldsTheBound holds MEM-3: a file past 1 MiB is refused for a read and for a change, a file at
// the bound is read, a change that would leave a file past the bound is refused, and the owner can still
// forget a line of a file at the bound.
func memoryHoldsTheBound(t *testing.T) {
	head := "- a line\n"
	atBound := head + strings.Repeat("x", v1alpha1.MaxMemoryFile-len(head)-1) + "\n"
	require.Len(t, atBound, v1alpha1.MaxMemoryFile)
	bot := memoryHome(t, map[string]string{"MEMORY.md": atBound, "big.md": atBound + "y"})

	big := memoryOf(t, bot, "big.md")
	assert.Equal(t, http.StatusRequestEntityTooLarge, big.status, "MEM-3: %s", big.raw[:min(len(big.raw), 200)])
	assert.Equal(t, v1alpha1.ErrMemoryTooLarge, big.code, "MEM-3")
	for _, route := range []string{"edit", "forget"} {
		text := `,"text":"x"`
		if route == "forget" {
			text = ""
		}
		got := memoryChange(t, bot, route, `{"file":"big.md","line":1,"was":"- a line"`+text+`}`)
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.status, "MEM-3: %s %s", route, got.raw)
		assert.Equal(t, v1alpha1.ErrMemoryTooLarge, got.code, "MEM-3: %s", route)
	}

	// A file that is not regular has no size that bounds a read (a FIFO, or a link to /dev/zero), so
	// it is not read, for a read or for a change.
	special := memoryHome(t, nil)
	runFile(t, []byte("- one\n"), "memory", "special", special, "MEMORY.md")
	fifo := memoryOf(t, special, "MEMORY.md")
	assert.Equal(t, http.StatusNotFound, fifo.status, "MEM-3: %s", fifo.raw)
	assert.Equal(t, v1alpha1.ErrNotFound, fifo.code, "MEM-3: a file that is not regular")
	notRegular := memoryChange(t, special, "forget", `{"file":"MEMORY.md","line":1,"was":"- one"}`)
	assert.Equal(t, http.StatusNotFound, notRegular.status, "MEM-3: %s", notRegular.raw)

	read := memoryOf(t, bot, "MEMORY.md")
	assert.Equal(t, http.StatusOK, read.status, "MEM-3: a file at the bound is read")
	grow := memoryChange(t, bot, "edit", `{"file":"MEMORY.md","line":1,"was":"- a line","text":"- a longer line"}`)
	assert.Equal(t, http.StatusRequestEntityTooLarge, grow.status, "MEM-3: %s", grow.raw)
	assert.Equal(t, v1alpha1.ErrMemoryTooLarge, grow.code, "MEM-3: a change that leaves the file past the bound")
	forget := memoryChange(t, bot, "forget", `{"file":"MEMORY.md","line":1,"was":"- a line"}`)
	assert.Equal(t, http.StatusNoContent, forget.status, "MEM-3: the owner can still forget a line: %s", forget.raw)
	var file v1alpha1.MemoryFile
	memoryOf(t, bot, "MEMORY.md").unmarshal(t, &file)
	assert.Equal(t, atBound[len(head):], file.Content, "MEM-3")
}
