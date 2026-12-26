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

// since0370 skips a test of release 0.37.0 against a daemon that serves an earlier one.
func since0370(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 37) {
				t.Skipf("the daemon serves %s %s, before 0.37.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// foldersAreTheOwnersAlone holds DIR-1.
func foldersAreTheOwnersAlone(t *testing.T) {
	var controller struct {
		Socket string `json:"socket"`
		Owner  int    `json:"owner"`
	}
	require.NoError(t, json.Unmarshal(run(t, "controller-socket"), &controller))
	assert.NotEqual(t, os.Getuid(), controller.Owner)
	bot := unique("folders")
	putBot(t, bot, "")
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/objects/Bot/" + bot + "/folders", ""},
		{http.MethodPost, "/objects/Bot/" + bot + "/folders/remove", "{}"},
		{http.MethodPost, "/objects/Bot/" + bot + "/folders/check", ""},
		{http.MethodGet, "/folders", ""},
		{http.MethodGet, "/folders/none/size", ""},
		{http.MethodPost, "/folders/remove", `{"uid":"none"}`},
	} {
		got := do(t, controller.Socket, route.method, v1alpha1.Prefix+route.path, []byte(route.body))
		assert.Equal(t, http.StatusForbidden, got.status, "%s %s: %s", route.method, route.path, got.raw)
		assert.Equal(t, v1alpha1.ErrFoldersForbidden, got.code, got.raw)
	}
}

// foldersRefusals holds what of DIR-2, DIR-3, DIR-6, DIR-7 and DIR-8 needs no folder on the PC.
func foldersRefusals(t *testing.T) {
	bot := unique("folders")
	putBot(t, bot, "")
	path := "/objects/Bot/" + bot + "/folders"

	unknown := api(t, http.MethodGet, "/objects/Bot/"+unique("folders")+"/folders", nil)
	assert.Equal(t, http.StatusNotFound, unknown.status, unknown.raw)
	unknown = api(t, http.MethodPost, "/objects/Bot/"+unique("folders")+"/folders/remove", []byte("{}"))
	assert.Equal(t, http.StatusNotFound, unknown.status, unknown.raw)

	listed := api(t, http.MethodGet, path, nil)
	assert.Equal(t, http.StatusOK, listed.status, listed.raw)
	checked := api(t, http.MethodPost, path+"/check", nil)
	assert.Equal(t, http.StatusNoContent, checked.status, checked.raw)
	unknown = api(t, http.MethodPost, "/objects/Bot/"+unique("folders")+"/folders/check", nil)
	assert.Equal(t, http.StatusNotFound, unknown.status, unknown.raw)
	sized := api(t, http.MethodGet, "/folders/none/size", nil)
	assert.Equal(t, http.StatusOK, sized.status, sized.raw)
	running := api(t, http.MethodPost, path+"/remove", []byte("{}"))
	assert.Equal(t, v1alpha1.ErrBotBusy, running.code, running.raw)

	stopped := api(t, http.MethodPost, "/objects/Bot/"+bot+"/stop", nil)
	require.Equal(t, http.StatusOK, stopped.status, stopped.raw)
	removed := api(t, http.MethodPost, path+"/remove", []byte("{}"))
	assert.Equal(t, http.StatusNoContent, removed.status, removed.raw)

	left := api(t, http.MethodGet, "/folders", nil)
	assert.Equal(t, http.StatusOK, left.status, left.raw)
	unnamed := api(t, http.MethodPost, "/folders/remove", []byte("{}"))
	assert.Equal(t, http.StatusBadRequest, unnamed.status, unnamed.raw)
	gone := api(t, http.MethodPost, "/folders/remove", []byte(`{"uid":"none"}`))
	assert.Equal(t, http.StatusNoContent, gone.status, gone.raw)
}
