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

// since0630 skips a test of release 0.63.0 against a daemon that serves an earlier one.
func since0630(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 63) {
				t.Skipf("the daemon serves %s %s, before 0.63.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// botChangesAreTheOwnersAlone holds CHG-1's refusals.
func botChangesAreTheOwnersAlone(t *testing.T) {
	var controller struct {
		Socket string `json:"socket"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	other := do(t, controller.Socket, http.MethodGet, v1alpha1.Prefix+"/bot-changes?bot=any", nil)
	assert.Equal(t, http.StatusForbidden, other.status, other.raw)
	assert.Equal(t, v1alpha1.ErrLoginForbidden, other.code, other.raw)
	unnamed := api(t, http.MethodGet, "/bot-changes", nil)
	assert.Equal(t, v1alpha1.ErrInvalidRequest, unnamed.code, unnamed.raw)
}

// botChangesRecordWhatChanged holds CHG-2 and what of CHG-4 needs no wait.
func botChangesRecordWhatChanged(t *testing.T) {
	name := unique("recorded")
	list := func() []v1alpha1.BotChange {
		got := api(t, http.MethodGet, "/bot-changes?bot="+name, nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		assert.NotContains(t, string(got.raw), "Reviewer", "a line holds no value")
		var changes v1alpha1.List[v1alpha1.BotChange]
		got.unmarshal(t, &changes)
		require.NotNil(t, changes.Items)
		return changes.Items
	}
	assert.Empty(t, list())

	putBot(t, name, "")
	for _, role := range []string{"Reviewer", "Game Lead", "Game Lead"} {
		got := api(t, http.MethodPut, "/objects/Bot/"+name, bot(name, "", role))
		require.Equal(t, http.StatusOK, got.status, got.raw)
	}
	lines := list()
	require.Len(t, lines, 2, "%+v", lines)
	changed, created := lines[0], lines[1]
	assert.Equal(t, v1alpha1.BotChangeChanged, changed.Change)
	assert.Equal(t, 2, changed.Count, "the same change again joins its line, and a put of nothing is none")
	require.NotNil(t, changed.Since)
	assert.False(t, changed.Since.After(changed.At))
	require.Len(t, changed.Fields, 1)
	assert.Regexp(t, `^spec(\.[A-Za-z]+)+$`, changed.Fields[0])
	assert.Equal(t, v1alpha1.BotChangeCreated, created.Change)
	assert.Equal(t, 1, created.Count)
	for _, line := range lines {
		assert.Equal(t, name, line.Bot)
		assert.NotEmpty(t, line.Owner)
		require.NotNil(t, line.UID)
		assert.Equal(t, os.Getuid(), *line.UID)
		assert.Empty(t, line.ByBot)
	}

	// The class is named beside the Bot of interface 1, and a change of it alone is one.
	moved := unique("recorded")
	class := func(named string) []byte {
		return []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"` + moved + `"},` +
			`"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"},` +
			`"workspaces":[{"name":"main","template":{"class":"` + named + `","lifetime":"Bot"}}]}}`)
	}
	made := api(t, http.MethodPut, "/objects/Bot/"+moved, class("container"))
	require.Equal(t, http.StatusCreated, made.status, made.raw)
	put := api(t, http.MethodPut, "/objects/Bot/"+moved, class("standard"))
	require.Equal(t, http.StatusOK, put.status, put.raw)
	got := api(t, http.MethodGet, "/bot-changes?bot="+moved, nil)
	var ofMoved v1alpha1.List[v1alpha1.BotChange]
	got.unmarshal(t, &ofMoved)
	require.Len(t, ofMoved.Items, 2, "%s", got.raw)
	assert.Equal(t, []string{"spec.workspaces"}, ofMoved.Items[0].Fields)
	cleared := api(t, http.MethodDelete, "/objects/Bot/"+moved, nil)
	require.Equal(t, http.StatusNoContent, cleared.status, cleared.raw)

	gone := api(t, http.MethodDelete, "/objects/Bot/"+name, nil)
	require.Equal(t, http.StatusNoContent, gone.status, gone.raw)
	lines = list()
	require.Len(t, lines, 1, "%+v", lines)
	assert.Equal(t, v1alpha1.BotChangeDeleted, lines[0].Change)
}
