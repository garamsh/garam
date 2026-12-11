//go:build conformance

package server

import (
	"encoding/json"
	"net/http"
	"os"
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
