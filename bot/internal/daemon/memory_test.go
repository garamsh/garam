package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// statting is the fake provider with a bounded read that counts the reads that overlap, to show the
// daemon orders its changes, and that refuses a path a link is planted at as interface 3's does.
type statting struct {
	*workspacefake.Provider
	// reading is the changes between their read and their write now, and most is its highest.
	reading, most atomic.Int32
	// pause holds a read for this long, so overlapping changes would show.
	pause time.Duration
	// reads is the files read.
	reads atomic.Int32
	// linked is the paths a link is planted at, which a bounded read refuses.
	linked map[string]bool
}

func (s *statting) ReadFileBounded(ctx context.Context, name workspace.Name, path string, limit int64) ([]byte, error) {
	s.reads.Add(1)
	if s.linked[path] {
		return nil, fmt.Errorf("%w: %s passes through a link", workspace.ErrInvalid, path)
	}
	if s.pause > 0 {
		n := s.reading.Add(1)
		for {
			m := s.most.Load()
			if n <= m || s.most.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(s.pause)
	}
	return s.Provider.ReadFileBounded(ctx, name, path, limit)
}

func (s *statting) WriteFile(ctx context.Context, name workspace.Name, path string, content []byte) error {
	err := s.Provider.WriteFile(ctx, name, path, content)
	if s.pause > 0 {
		s.reading.Add(-1)
	}
	return err
}

// memoryOf is the place with the Bot ada, whose workspace the fake provider runs, and the memory
// over it.
func memoryOf(t *testing.T) (Memory, *statting, workspace.Name, Service) {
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
	provider := &statting{Provider: workspacefake.New(workspace.Capabilities{Labels: true, BoundedRead: true})}
	name := workspaceName(svc.Place().ID, "ada", held.UID, "main", false)
	_, _, err = provider.Create(t.Context(), name, workspace.Spec{
		Image:     "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
	})
	require.NoError(t, err)
	return NewMemory(svc, []WorkspaceProvider{{Name: "container", Provider: provider}}), provider, name, svc
}

// stopping is a provider that keeps what it ended for memory.
type stopping struct {
	workspace.Provider
	stops map[workspace.Name][]hostworkspace.MemoryStop
}

func (s *stopping) MemoryStops(name workspace.Name) ([]hostworkspace.MemoryStop, error) {
	return s.stops[name], nil
}

// A done message is answered with what was ended for memory while its task ran, wherever among the
// Bot's workspaces it ran (MSG-18).
func TestMemoryStops_MSG18_AreAnsweredWithTheMessage(t *testing.T) {
	_, provider, name, svc := memoryOf(t)
	held := &stopping{Provider: provider, stops: map[workspace.Name][]hostworkspace.MemoryStop{}}
	memory := NewMemory(svc, []WorkspaceProvider{{Name: "container", Provider: held}})
	_, err := svc.GiveMessage("ada", "m1", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(svc.(*service).opts.StateDir), "ada"))
	began := time.Now()
	require.NoError(t, records.Start("m1", began))
	require.NoError(t, records.Finish("m1", agent.OutcomeCompleted, "done", began.Add(time.Minute)))
	held.stops[name] = []hostworkspace.MemoryStop{{At: began.Add(time.Second), Kind: hostworkspace.MemoryStopCommand}}

	answer := memoryRequest(t, memoryHandler(svc, memory, true), http.MethodGet, "/objects/Bot/ada/messages/m1", "")

	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	var message v1alpha1.Message
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &message))
	assert.True(t, message.StoppedForMemory)
}

// late answers what was ended for memory from the second look on, as a
// runner that had not looked yet.
type late struct {
	stopping
	looks int
}

func (l *late) MemoryStops(name workspace.Name) ([]hostworkspace.MemoryStop, error) {
	if l.looks++; l.looks == 1 {
		return nil, nil
	}
	return l.stopping.MemoryStops(name)
}

// A message that just failed for no known reason is looked at once more.
func TestMemoryStops_MSG18_AreLookedForAgainAfterAJustFailedTask(t *testing.T) {
	_, provider, name, svc := memoryOf(t)
	held := &late{stopping: stopping{Provider: provider, stops: map[workspace.Name][]hostworkspace.MemoryStop{}}}
	memory := NewMemory(svc, []WorkspaceProvider{{Name: "container", Provider: held}})
	_, err := svc.GiveMessage("ada", "m1", v1alpha1.NewMessage{Content: "hello"})
	require.NoError(t, err)
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(svc.(*service).opts.StateDir), "ada"))
	now := time.Now()
	require.NoError(t, records.Start("m1", now.Add(-time.Minute)))
	require.NoError(t, records.Finish("m1", agent.OutcomeFailed, "", now))
	held.stops[name] = []hostworkspace.MemoryStop{{At: now, Kind: hostworkspace.MemoryStopTurn}}

	answer := memoryRequest(t, memoryHandler(svc, memory, true), http.MethodGet, "/objects/Bot/ada/messages/m1", "")

	require.Equal(t, http.StatusOK, answer.Code, answer.Body.String())
	var message v1alpha1.Message
	require.NoError(t, json.Unmarshal(answer.Body.Bytes(), &message))
	assert.Equal(t, v1alpha1.ReasonOutOfMemory, message.Reason)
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

func TestMemory_MEM3_RefusesAFilePastTheBoundAndReadsOneAtIt(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", strings.Repeat("x", v1alpha1.MaxMemoryFile+1))
	_, err := memory.File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrMemoryTooLarge)
	assert.ErrorIs(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "x"}), ErrMemoryTooLarge)

	put(t, provider, name, "/workspace/MEMORY.md", strings.Repeat("x", v1alpha1.MaxMemoryFile))
	_, err = memory.File(t.Context(), "ada", "MEMORY.md")
	assert.NoError(t, err, "a file at the bound is read")
}

func TestMemory_MEM3_ALinkInThePathIsNotFollowed(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\n")
	provider.linked = map[string]bool{"/workspace/MEMORY.md": true}
	_, err := memory.File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorContains(t, err, "link")
	assert.ErrorIs(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "- one"}), ErrNotFound)
}

func TestMemory_MEM3_AProviderWithNoBoundedReadServesNoMemory(t *testing.T) {
	memory, _, name, svc := memoryOf(t)
	// A provider that offers no bounded read serves no memory: it would follow a planted link.
	bare := workspacefake.New(workspace.Capabilities{Labels: true})
	_, _, err := bare.Create(t.Context(), name, workspace.Spec{
		Image:     "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
	})
	require.NoError(t, err)
	require.NoError(t, bare.WriteFile(t.Context(), name, "/workspace/MEMORY.md", []byte("- one\n")))
	_, err = NewMemory(svc, []WorkspaceProvider{{Name: "container", Provider: bare}}).File(t.Context(), "ada", "MEMORY.md")
	assert.ErrorIs(t, err, ErrNotKept)
	_ = memory
}

func TestMemory_MEM3_AnEditThatLeavesTheFilePastTheBoundIsRefusedAndAForgetStillWorks(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	filler := strings.Repeat("y", 1000) + "\n"
	head := "- a\n"
	content := head + strings.Repeat(filler, (v1alpha1.MaxMemoryFile-len(head))/len(filler))
	content += strings.Repeat("z", v1alpha1.MaxMemoryFile-len(content)-1) + "\n" // exactly the bound
	require.Len(t, content, v1alpha1.MaxMemoryFile)
	put(t, provider, name, "/workspace/MEMORY.md", content)

	err := memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "- a", Text: "- a longer line"})
	assert.ErrorIs(t, err, ErrMemoryTooLarge)
	got, rerr := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, rerr)
	assert.Equal(t, content, string(got), "a refused change writes nothing")

	require.NoError(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "- a"}))
	got, rerr = provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, rerr)
	assert.Equal(t, content[len(head):], string(got), "the owner can still forget a line of a file at the bound")
}

func TestMemory_MEM5_AnEditKeepsTheLinesOwnEnding(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	put(t, provider, name, "/workspace/MEMORY.md", "- one\r\n- two\r\n")
	require.NoError(t, memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: 1, Was: "- one", Text: "- 1"}))
	got, err := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	assert.Equal(t, "- 1\r\n- two\r\n", string(got))
}

func TestMemory_MEM7_TheDaemonOrdersItsOwnChanges(t *testing.T) {
	memory, provider, name, _ := memoryOf(t)
	const n = 8
	var seed strings.Builder
	for i := range n {
		fmt.Fprintf(&seed, "- %d\n", i)
	}
	put(t, provider, name, "/workspace/MEMORY.md", seed.String())
	provider.pause = 10 * time.Millisecond

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = memory.Change(t.Context(), "ada", v1alpha1.MemoryEdit{File: "MEMORY.md", Line: i + 1, Was: fmt.Sprintf("- %d", i), Text: fmt.Sprintf("- %d changed", i)})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		assert.NoError(t, err, "change %d", i)
	}
	assert.EqualValues(t, 1, provider.most.Load(), "no change reads while another has read and not yet written")
	provider.pause = 0
	got, err := provider.ReadFile(t.Context(), name, "/workspace/MEMORY.md")
	require.NoError(t, err)
	for i := range n {
		assert.Contains(t, string(got), fmt.Sprintf("- %d changed\n", i), "no change is lost to another")
	}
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
