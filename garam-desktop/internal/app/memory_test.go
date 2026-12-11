package app_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// home is the files of one bot's home the stand-in daemon serves, which
// the stand-in changes as the daemon does: a line replaced or dropped
// where it still holds what the client read (MEM-5, MEM-6).
type home struct {
	mu    sync.Mutex
	files map[string]string
	// refuse answers every route with a refusal, where set.
	refuse http.HandlerFunc
	calls  []string
}

func (h *home) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, v1alpha1.Prefix))
	if h.refuse != nil {
		h.refuse(w, r)
		return
	}
	prefix := v1alpha1.Prefix + "/objects/Bot/ada/memory"
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	switch {
	case r.Method == http.MethodGet && (rest == "" || strings.HasPrefix(rest, "/")):
		file := v1alpha1.MemoryIndex
		if rest != "" {
			file = strings.TrimPrefix(rest, "/")
		}
		content, ok := h.files[file]
		if !ok && file != v1alpha1.MemoryIndex {
			refuse(http.StatusNotFound, v1alpha1.ErrNotFound)(w, r)
			return
		}
		h.json(w, v1alpha1.MemoryFile{File: file, Content: content})
	case r.Method == http.MethodPost && (rest == "/edit" || rest == "/forget"):
		var edit v1alpha1.MemoryEdit
		if err := json.NewDecoder(r.Body).Decode(&edit); err != nil || (rest == "/edit") != (edit.Text != "") {
			refuse(http.StatusBadRequest, v1alpha1.ErrInvalidRequest)(w, r)
			return
		}
		lines := strings.SplitAfter(h.files[edit.File], "\n")
		if edit.Line < 1 || edit.Line > len(lines) || strings.TrimRight(lines[edit.Line-1], "\n") != edit.Was {
			refuse(http.StatusConflict, v1alpha1.ErrMemoryChanged)(w, r)
			return
		}
		if edit.Text == "" {
			lines = append(lines[:edit.Line-1], lines[edit.Line:]...)
		} else {
			lines[edit.Line-1] = edit.Text + "\n"
		}
		h.files[edit.File] = strings.Join(lines, "")
		w.WriteHeader(http.StatusNoContent)
	default:
		refuse(http.StatusNotFound, v1alpha1.ErrNotFound)(w, r)
	}
}

func (h *home) json(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// serveHome serves the reference daemon, which answers its versions as
// 0.7.0, with the memory routes of h.
func serveHome(t *testing.T, h *home) {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	mux := http.NewServeMux()
	mux.Handle("/", daemon.Handler())
	mux.Handle(v1alpha1.Prefix+"/objects/Bot/ada/memory", h)
	mux.Handle(v1alpha1.Prefix+"/objects/Bot/ada/memory/", h)
	server := &http.Server{Handler: mux, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

const index = "# Memory\n- [Trips](memory/travel.md) where we went\n\n- likes tea\n- [Trips again](memory/travel.md) more\n- [Odd](memory/a..b.md) not a file\n"

func TestMemory_ReadsTheIndexLinesWithTheirNumbersAndTheFilesTheyPointAt(t *testing.T) {
	serveHome(t, &home{files: map[string]string{v1alpha1.MemoryIndex: index}})

	view, err := app.NewMemoryService(place.New(nil)).Memory(t.Context(), "ada")

	require.NoError(t, err)
	assert.Equal(t, app.MemoryRead, view.State)
	assert.Equal(t, v1alpha1.MemoryIndex, view.File)
	assert.Equal(t, []string{"travel.md"}, view.Files, "a file is listed once, and a name the daemon refuses is not a file")
	assert.Equal(t, []app.MemoryLine{
		{Number: 1, Text: "# Memory"},
		{Number: 2, Text: "- [Trips](memory/travel.md) where we went", File: "travel.md"},
		{Number: 4, Text: "- likes tea"},
		{Number: 5, Text: "- [Trips again](memory/travel.md) more", File: "travel.md"},
		{Number: 6, Text: "- [Odd](memory/a..b.md) not a file"},
	}, view.Lines, "the numbers are the file's, which skip the blank line")
}

func TestMemory_ABotThatWroteNoIndexHasNoLines(t *testing.T) {
	serveHome(t, &home{files: map[string]string{}})

	view, err := app.NewMemoryService(place.New(nil)).Memory(t.Context(), "ada")

	require.NoError(t, err)
	assert.Equal(t, app.MemoryRead, view.State)
	assert.Empty(t, view.Lines)
	assert.NotNil(t, view.Lines, "the page maps over a list, never null")
	assert.NotNil(t, view.Files)
}

func TestMemory_ReadsATopicFile(t *testing.T) {
	serveHome(t, &home{files: map[string]string{"travel.md": "Lisbon\nPorto\n"}})
	service := app.NewMemoryService(place.New(nil))

	view, err := service.MemoryFile(t.Context(), "ada", "travel.md")
	require.NoError(t, err)
	assert.Equal(t, "travel.md", view.File)
	assert.Equal(t, []app.MemoryLine{{Number: 1, Text: "Lisbon"}, {Number: 2, Text: "Porto"}}, view.Lines)

	missing, err := service.MemoryFile(t.Context(), "ada", "gone.md")
	require.NoError(t, err)
	assert.Equal(t, app.MemoryNotFound, missing.State)
}

func TestMemory_EditsAndForgetsALineAndTheNextReadHoldsTheChange(t *testing.T) {
	h := &home{files: map[string]string{v1alpha1.MemoryIndex: "- one\n- two\n- three\n"}}
	serveHome(t, h)
	service := app.NewMemoryService(place.New(nil))

	edited, err := service.EditMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 2, "- two", "  - 2  ")
	require.NoError(t, err)
	assert.Equal(t, app.MemoryDone, edited.State)
	forgot, err := service.ForgetMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 1, "- one")
	require.NoError(t, err)
	assert.Equal(t, app.MemoryDone, forgot.State)

	view, err := service.Memory(t.Context(), "ada")
	require.NoError(t, err)
	assert.Equal(t, []app.MemoryLine{{Number: 1, Text: "- 2"}, {Number: 2, Text: "- three"}}, view.Lines)
	assert.Equal(t, "- 2\n- three\n", h.files[v1alpha1.MemoryIndex], "the file the bot reads next is the one the daemon wrote")
}

func TestMemory_ALineThatChangedIsAnAnswerAndChangesNothing(t *testing.T) {
	h := &home{files: map[string]string{v1alpha1.MemoryIndex: "- one\n- two\n"}}
	serveHome(t, h)
	service := app.NewMemoryService(place.New(nil))

	stale, err := service.EditMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 1, "- two", "x")
	require.NoError(t, err)
	assert.Equal(t, app.MemoryChanged, stale.State)
	staleForget, err := service.ForgetMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 3, "- two")
	require.NoError(t, err)
	assert.Equal(t, app.MemoryChanged, staleForget.State)
	assert.Equal(t, "- one\n- two\n", h.files[v1alpha1.MemoryIndex])
}

func TestMemory_AnEditWithNoTextIsRefusedBeforeItReachesTheDaemon(t *testing.T) {
	h := &home{files: map[string]string{v1alpha1.MemoryIndex: "- one\n"}}
	serveHome(t, h)

	_, err := app.NewMemoryService(place.New(nil)).EditMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 1, "- one", "   ")

	require.Error(t, err)
	assert.Empty(t, h.calls, "nothing was asked of the daemon")
}

func TestMemory_RefusalsOfTheDaemonAreStatesThePageActsOn(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		code   string
		state  app.MemoryState
	}{
		"no home":            {http.StatusNotFound, v1alpha1.ErrNoHome, app.MemoryNoHome},
		"a stopped bot":      {http.StatusConflict, v1alpha1.ErrWorkspaceStopped, app.MemoryStopped},
		"a file too large":   {http.StatusRequestEntityTooLarge, v1alpha1.ErrMemoryTooLarge, app.MemoryTooLarge},
		"another account":    {http.StatusForbidden, v1alpha1.ErrMemoryForbidden, app.MemoryForbidden},
		"a bot that is gone": {http.StatusNotFound, v1alpha1.ErrNotFound, app.MemoryNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			serveHome(t, &home{refuse: refuse(tc.status, tc.code)})
			service := app.NewMemoryService(place.New(nil))

			view, err := service.Memory(t.Context(), "ada")
			require.NoError(t, err)
			assert.Equal(t, tc.state, view.State)
			assert.Empty(t, view.Lines)
			assert.NotEmpty(t, view.Detail)

			result, err := service.ForgetMemoryLine(t.Context(), "ada", v1alpha1.MemoryIndex, 1, "- one")
			require.NoError(t, err)
			assert.Equal(t, tc.state, result.State)
		})
	}
}

func TestMemory_ADaemonBeforeTheMemoryReleaseIsAState(t *testing.T) {
	// The reference daemon of the tree serves 0.7.0, so a stand-in
	// serves an earlier release, as a daemon not yet upgraded does.
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.HandleFunc(v1alpha1.VersionsPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"versions":[{"version":"v1alpha1","specRelease":"0.6.0"}]}`))
	})
	httpServer := &http.Server{Handler: mux, ConnContext: v1alpha1.ConnContext}
	go func() { _ = httpServer.Serve(listener) }()
	t.Cleanup(func() { _ = httpServer.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)

	view, err := app.NewMemoryService(place.New(nil)).Memory(t.Context(), "ada")

	require.NoError(t, err)
	assert.Equal(t, app.MemoryDaemonOlder, view.State)
}

func TestMemory_ABotTheReferencePlaceDoesNotHoldIsNotFound(t *testing.T) {
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	require.NoError(t, place.New(nil).Check(t.Context()))

	view, err := app.NewMemoryService(place.New(nil)).Memory(t.Context(), "nobody")

	require.NoError(t, err)
	assert.Equal(t, app.MemoryNotFound, view.State, "the reference holds no such bot")
}
