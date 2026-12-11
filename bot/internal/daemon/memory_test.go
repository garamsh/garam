package daemon

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

// memoryOf is the place with the Bot ada, whose workspace the fake provider runs, and the memory
// over it.
func memoryOf(t *testing.T) (Memory, workspace.Provider, workspace.Name, Service) {
	t.Helper()
	dir := t.TempDir()
	svc, err := NewService(Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:        filepath.Join(dir, "bindings"),
		WorkspaceProviders: map[string]map[string]string{"container": {"claude-code": "registry.example/claude-code@sha256:0000"}},
	})
	require.NoError(t, err)
	_, _, err = svc.PutObject(v1alpha1.KindWorkspaceClass, "standard", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"WorkspaceClass",`+
		`"metadata":{"name":"standard"},"spec":{"provider":"container","resources":{"cpu":"1","memory":"1Gi","disk":"1Gi"}}}`), Precondition{})
	require.NoError(t, err)
	putAda(t, svc, false)
	held, ok, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.True(t, ok)
	provider := workspacefake.New(workspace.Capabilities{Labels: true})
	name := workspaceName(svc.Place().ID, "ada", held.UID, "main", false)
	_, _, err = provider.Create(t.Context(), name, workspace.Spec{
		Image:     "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
	})
	require.NoError(t, err)
	return NewMemory(svc, []WorkspaceProvider{{Name: "container", Provider: provider}}), provider, name, svc
}

func put(t *testing.T, p workspace.Provider, name workspace.Name, path, content string) {
	t.Helper()
	require.NoError(t, p.WriteFile(t.Context(), name, path, []byte(content)))
}

func TestMemory_MEM2_ReadsTheIndexAndATopicFromTheHome(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- [travel](memory/travel.md) trips\n- likes tea\n")
	put(t, provider, name, "/workspace/memory/travel.md", "Lisbon in May\n")

	index, err := memory.File(t.Context(), "ada", "MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MemoryFile{File: "MEMORY.md", Content: "- [travel](memory/travel.md) trips\n- likes tea\n"}, index)
	topic, err := memory.File(t.Context(), "ada", "travel.md")
	require.NoError(t, err)
	assert.Equal(t, "Lisbon in May\n", topic.Content)
}

func TestMemory_MEM2_AnIndexTheBotHasNotWrittenIsEmptyAndATopicIsNotFound(t *testing.T) {
	memory, _, _, _ := memoryOf(t)
	index, err := memory.File(t.Context(), "ada", "MEMORY.md")
	require.NoError(t, err)
	assert.Empty(t, index.Content)
	_, err = memory.File(t.Context(), "ada", "travel.md")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestMemory_MEM1_RefusesABotWithNoHomeOrNoWorkspaceRunning(t *testing.T) {
	memory, provider, name, svc := memoryOf(t)
	_, err := memory.File(t.Context(), "nobody", "MEMORY.md")
	assert.ErrorIs(t, err, ErrNotFound)

	_, err = NewMemory(svc, nil).File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrNoHome, "the daemon links no provider the class names")

	_, err = provider.Stop(t.Context(), name, time.Second)
	require.NoError(t, err)
	_, err = memory.File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrWorkspaceStopped)
	assert.ErrorIs(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "a"}), ErrWorkspaceStopped)

	require.NoError(t, provider.Delete(t.Context(), name))
	_, err = memory.File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrNoHome, "the Bot's workspace is not made yet")
}

func TestMemory_MEM3_RefusesAFilePastTheBound(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", strings.Repeat("x", v1alpha1.MaxMemoryFile+1))
	_, err := memory.File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrMemoryTooLarge)
	assert.ErrorIs(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "x"}), ErrMemoryTooLarge)
}

func TestMemory_MEM5_EditsOneLineAndKeepsTheRest(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\n- two\n- three")
	require.NoError(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 2, Was: "- two", Text: "- 2"}))
	got, err := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- one\n- 2\n- three", string(got))
	// The last line, which carried no newline, is edited as well.
	require.NoError(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 3, Was: "- three", Text: "- 3"}))
	got, err = provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- one\n- 2\n- 3\n", string(got))
}

func TestMemory_MEM5_RefusesALineThatChangedOrIsNotThere(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\n- two\n")
	for _, edit := range []v1alpha1.MemoryEdit{
		{File: "MEMORY.md", Line: 1, Was: "- two", Text: "x"},
		{File: "MEMORY.md", Line: 3, Was: "- two", Text: "x"},
		{File: "MEMORY.md", Line: 3, Was: "- two"},
	} {
		assert.ErrorIs(t, memory.Change(t.Context(), "ada", edit), ErrMemoryChanged, "%+v", edit)
	}
	got, err := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- one\n- two\n", string(got), "a refused change writes nothing")
	missing := memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "gone.md", Line: 1, Was: "a", Text: "b"})
	assert.ErrorIs(t, missing, ErrNotFound)
}

func TestMemory_MEM5_RefusesARequestThatNamesNoLine(t *testing.T) {
	memory, _, _, _ := memoryOf(t)
	long := strings.Repeat("x", v1alpha1.MaxMemoryLine+1)
	for name, edit := range map[string]v1alpha1.MemoryEdit{
		"another file":   {File: "../x.md", Line: 1, Was: "a", Text: "b"},
		"a path":         {File: "a/b.md", Line: 1, Was: "a", Text: "b"},
		"line zero":      {File: "MEMORY.md", Line: 0, Was: "a", Text: "b"},
		"no was":         {File: "MEMORY.md", Line: 1, Text: "b"},
		"two lines was":  {File: "MEMORY.md", Line: 1, Was: "a\nb", Text: "b"},
		"two lines text": {File: "MEMORY.md", Line: 1, Was: "a", Text: "b\nc"},
		"long text":      {File: "MEMORY.md", Line: 1, Was: "a", Text: long},
	} {
		assert.ErrorIs(t, memory.Change(t.Context(), "ada", edit), ErrInvalidRequest, name)
	}
}

func TestMemory_MEM6_ForgetsOneLineOfATopicToo(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/memory/travel.md", "Lisbon\nPorto\n")
	require.NoError(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "travel.md", Line: 1, Was: "Lisbon"}))
	got, err := memory.File(t.Context(), "ada", "travel.md")
	require.NoError(t, err)
	assert.Equal(t, "Porto\n", got.Content)
}

// peerContext is a request context whose connection's peer is this process, read from the kernel as
// T-4 reads one.
func peerContext(t *testing.T) context.Context {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	require.NoError(t, err)
	var conns []net.Conn
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), fmt.Sprintf("peer-%d", i))
		conn, err := net.FileConn(file)
		require.NoError(t, err)
		require.NoError(t, file.Close())
		conns = append(conns, conn)
	}
	t.Cleanup(func() {
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return v1alpha1.ConnContext(context.Background(), conns[0])
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// memoryHandler serves memory, to this process's account as the place owner, or to another uid's.
func memoryHandler(svc Service, memory Memory, owner bool) http.Handler {
	owners := []int{os.Geteuid()}
	if !owner {
		owners = []int{os.Geteuid() + 1}
	}
	return NewHandler(svc, func() []int { return []int{os.Geteuid()} }, owners, quiet, WithMemory(memory))
}

func memoryRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(peerContext(t), method, v1alpha1.Prefix+path, bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMemoryRoutes_MEM4_AreTheOwnersAlone(t *testing.T) {
	memory, provider, name, svc := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\n")
	h := memoryHandler(svc, memory, false)

	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/objects/Bot/ada/memory", ""},
		{http.MethodGet, "/objects/Bot/ada/memory/travel.md", ""},
		{http.MethodPost, "/objects/Bot/ada/memory/edit", `{"file":"MEMORY.md","line":1,"was":"- one","text":"x"}`},
		{http.MethodPost, "/objects/Bot/ada/memory/forget", `{"file":"MEMORY.md","line":1,"was":"- one"}`},
	} {
		got := memoryRequest(t, h, route.method, route.path, route.body)
		assert.Equal(t, http.StatusForbidden, got.Code, "%s %s", route.method, route.path)
		assert.Contains(t, got.Body.String(), v1alpha1.ErrMemoryForbidden)
	}
	unchanged, err := memory.File(t.Context(), "ada", "MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- one\n", unchanged.Content, "a refused peer changes nothing")
}

func TestMemoryRoutes_ReadEditAndForgetOverTheHandler(t *testing.T) {
	memory, provider, name, svc := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\n- two\n")
	h := memoryHandler(svc, memory, true)

	got := memoryRequest(t, h, http.MethodGet, "/objects/Bot/ada/memory", "")
	assert.Equal(t, http.StatusOK, got.Code, got.Body.String())
	assert.JSONEq(t, `{"file":"MEMORY.md","content":"- one\n- two\n"}`, got.Body.String())

	edit := memoryRequest(t, h, http.MethodPost, "/objects/Bot/ada/memory/edit", `{"file":"MEMORY.md","line":1,"was":"- one","text":"- 1"}`)
	assert.Equal(t, http.StatusNoContent, edit.Code, edit.Body.String())
	stale := memoryRequest(t, h, http.MethodPost, "/objects/Bot/ada/memory/edit", `{"file":"MEMORY.md","line":1,"was":"- one","text":"- 1"}`)
	assert.Equal(t, http.StatusConflict, stale.Code)
	assert.Contains(t, stale.Body.String(), v1alpha1.ErrMemoryChanged)
	forgot := memoryRequest(t, h, http.MethodPost, "/objects/Bot/ada/memory/forget", `{"file":"MEMORY.md","line":2,"was":"- two"}`)
	assert.Equal(t, http.StatusNoContent, forgot.Code, forgot.Body.String())
	// What the Bot reads at its next task's start is what the owner left.
	read, err := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- 1\n", string(read))

	for name, route := range map[string]struct{ method, path, body string }{
		"an edit with no text":   {http.MethodPost, "/objects/Bot/ada/memory/edit", `{"file":"MEMORY.md","line":1,"was":"- 1"}`},
		"a forget with text":     {http.MethodPost, "/objects/Bot/ada/memory/forget", `{"file":"MEMORY.md","line":1,"was":"- 1","text":"x"}`},
		"a topic that is no md":  {http.MethodGet, "/objects/Bot/ada/memory/notes.txt", ""},
		"a body that is no JSON": {http.MethodPost, "/objects/Bot/ada/memory/edit", `nope`},
	} {
		bad := memoryRequest(t, h, route.method, route.path, route.body)
		assert.Equal(t, http.StatusBadRequest, bad.Code, name)
	}
}

func TestMemoryRoutes_MEM1_ADaemonWithoutAProviderGivesTheBotNoHome(t *testing.T) {
	_, _, _, svc := memoryOf(t)
	h := NewHandler(svc, func() []int { return []int{os.Geteuid()} }, []int{os.Geteuid()}, quiet)
	got := memoryRequest(t, h, http.MethodGet, "/objects/Bot/ada/memory", "")
	assert.Equal(t, http.StatusNotFound, got.Code)
	assert.Contains(t, got.Body.String(), v1alpha1.ErrNoHome)
	missing := memoryRequest(t, h, http.MethodGet, "/objects/Bot/nobody/memory", "")
	assert.Equal(t, http.StatusNotFound, missing.Code)
	assert.Contains(t, missing.Body.String(), v1alpha1.ErrNotFound)
}
