package fileserve_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
)

func TestShut_RefusesACallWithoutTheKey(t *testing.T) {
	var options application.Options
	fileserve.Shut(&options, "http://127.0.0.1:4000")
	var passed bool
	handler := options.Assets.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		passed = true
	}))
	for _, c := range []struct {
		method, path, key string
		passes            bool
	}{
		{http.MethodGet, "/", "", true},
		{http.MethodGet, "/assets/index.js", "", true},
		{http.MethodGet, "/wails/runtime.js", "", true},
		{http.MethodPost, "/wails/runtime", "", false},
		{http.MethodGet, "/wails/runtime", "", false},
		{http.MethodPost, "/wails/runtime", "guessed", false},
		{http.MethodGet, "/wails/stream/poll", "", false},
		{http.MethodPost, "/wails/stream/send", "", false},
		{http.MethodGet, "/wails/eventpayload/0123", "", false},
	} {
		passed = false
		r := httptest.NewRequest(c.method, "wails://localhost"+c.path, nil)
		r.Header.Set("X-Garam-Runtime-Key", c.key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		assert.Equal(t, c.passes, passed, "%s %s", c.method, c.path)
		if c.passes {
			assert.Equal(t, "frame-src http://127.0.0.1:4000", w.Header().Get("Content-Security-Policy"))
		} else {
			assert.Equal(t, http.StatusForbidden, w.Code, "%s %s", c.method, c.path)
		}
	}
}

func TestGuard_TakesABoundCallOnlyAsAPost(t *testing.T) {
	var passed bool
	handler := fileserve.Guard("key", "")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		passed = true
	}))
	for _, c := range []struct {
		method, path string
		passes       bool
	}{
		{http.MethodPost, "/wails/runtime", true},
		{http.MethodGet, "/wails/runtime", false},
		{http.MethodGet, "/wails/stream/poll", true},
	} {
		passed = false
		r := httptest.NewRequest(c.method, "wails://localhost"+c.path, nil)
		r.Header.Set("X-Garam-Runtime-Key", "key")
		handler.ServeHTTP(httptest.NewRecorder(), r)
		assert.Equal(t, c.passes, passed, "%s %s", c.method, c.path)
	}
}
