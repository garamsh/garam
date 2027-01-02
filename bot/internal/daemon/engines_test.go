package daemon_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/engines"
)

// engineMaker serves one engine's one file.
type engineMaker struct {
	server *httptest.Server
	asked  atomic.Int32
	mu     sync.Mutex
	// answers is how it answers: "" the file, "gone" none, "other" another, "stall" a byte and no more.
	answers string
}

func newEngineMaker(t *testing.T) *engineMaker {
	t.Helper()
	m := &engineMaker{}
	m.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.asked.Add(1)
		m.mu.Lock()
		answers := m.answers
		m.mu.Unlock()
		switch answers {
		case "gone":
			http.NotFound(w, r)
		case "other":
			_, _ = w.Write([]byte("evil"))
		case "stall":
			_, _ = w.Write([]byte("t"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			_, _ = w.Write([]byte("tool"))
		}
	}))
	t.Cleanup(m.server.Close)

	return m
}

func (m *engineMaker) answer(how string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.answers = how
}

// manager fetches version of claude-code from m into dir.
func (m *engineMaker) manager(dir, version string) *engines.Manager {
	sum := sha256.Sum256([]byte("tool"))

	return engines.New(engines.Options{Dir: dir, Arch: "arm64", Client: m.server.Client(), List: engines.List{Engines: []engines.Engine{{
		Name: "claude-code", Version: version, Maker: "A maker", License: "MIT", Terms: "https://example.test/terms",
		Programs: map[string]string{"claude": "claude"},
		Platforms: map[string][]engines.Piece{"arm64": {{
			URL: m.server.URL + "/" + version, Size: 4, Digest: "sha256:" + hex.EncodeToString(sum[:]),
			Unpack: engines.UnpackFile, To: "claude",
		}}},
	}}}})
}

// downloads are those of manager, with what they tell of.
func downloads(t *testing.T, manager *engines.Manager, refuses func() string, used ...func() ([]string, bool)) (*daemon.EngineDownloads, func() []string) {
	t.Helper()
	var inUse func() ([]string, bool)
	if len(used) > 0 {
		inUse = used[0]
	}
	var mu sync.Mutex
	var told []string
	f := newFixture(t)
	d := daemon.NewEngineDownloads(t.Context(), manager, refuses, func(harness string) {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, harness)
	}, inUse, f.opts.Logger)
	// t.Context ends before the cleanups run, and with it each download.
	t.Cleanup(d.Wait)

	return d, func() []string {
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), told...)
	}
}

func theEngine(t *testing.T, d *daemon.EngineDownloads) v1alpha1.Engine {
	t.Helper()
	list := d.List()
	require.Len(t, list, 1)

	return list[0]
}

// settled waits for the engine's download to end and answers the engine.
func settled(t *testing.T, d *daemon.EngineDownloads) v1alpha1.Engine {
	t.Helper()
	require.Eventually(t, func() bool { return theEngine(t, d).Download == nil }, 10*time.Second, time.Millisecond)

	return theEngine(t, d)
}

func started(t *testing.T, d *daemon.EngineDownloads) {
	t.Helper()
	_, err := d.Download("claude-code")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		e := theEngine(t, d)
		return e.Download != nil && e.Download.Bytes == 1
	}, 10*time.Second, time.Millisecond)
}

func TestTheEngineRoutesAreTheOwnersAlone(t *testing.T) {
	m := newEngineMaker(t)
	d, _ := downloads(t, m.manager(t.TempDir(), "1.0"), nil)
	f := newFixture(t)
	svc := f.start(t)
	routes := map[string]string{
		"/engines": http.MethodGet, "/engines/claude-code/download": http.MethodPost, "/engines/claude-code/cancel": http.MethodPost,
	}

	other := daemon.NewHandler(svc, ownUID, nil, f.opts.Logger, daemon.WithEngines(d))
	none := daemon.NewHandler(svc, ownUID, ownUID(), f.opts.Logger)
	for path, method := range routes {
		refused := serve(t, other, method, v1alpha1.Prefix+path, nil)
		assert.Equal(t, http.StatusForbidden, refused.status, path)
		assert.Equal(t, v1alpha1.ErrLoginForbidden, refused.body.Error, path)
		assert.Equal(t, http.StatusNotFound, serve(t, none, method, v1alpha1.Prefix+path, nil).status, path)
	}
	assert.Zero(t, m.asked.Load())

	owner := daemon.NewHandler(svc, ownUID, ownUID(), f.opts.Logger, daemon.WithEngines(d))
	listed := serve(t, owner, http.MethodGet, v1alpha1.Prefix+"/engines", nil)
	require.Equal(t, http.StatusOK, listed.status)
	var got v1alpha1.List[v1alpha1.Engine]
	require.NoError(t, json.Unmarshal([]byte(listed.raw), &got))
	require.Len(t, got.Items, 1)
	assert.Equal(t, http.StatusNotFound, serve(t, owner, http.MethodPost, v1alpha1.Prefix+"/engines/codex/cancel", nil).status)
}

func TestAnEngineDownloadIsToldAndCancelled(t *testing.T) {
	m := newEngineMaker(t)
	m.answer("stall")
	dir := t.TempDir()
	d, told := downloads(t, m.manager(dir, "1.0"), nil)
	started(t, d)
	// Asked again, it goes on.
	_, err := d.Download("claude-code")
	require.NoError(t, err)
	assert.EqualValues(t, 1, m.asked.Load())

	e, err := d.Cancel("claude-code")
	require.NoError(t, err)
	assert.Nil(t, e.Download)
	assert.Empty(t, e.Failure)
	assert.Empty(t, e.Installed)
	assert.Empty(t, told())

	m.answer("")
	_, err = d.Download("claude-code")
	require.NoError(t, err)
	assert.Equal(t, "1.0", settled(t, d).Installed)
	require.Eventually(t, func() bool { return len(told()) == 1 }, time.Second, time.Millisecond)
	assert.Equal(t, []string{"claude-code"}, told())
}

func TestWhyAnEngineDownloadFailed(t *testing.T) {
	m := newEngineMaker(t)
	full := ""
	d, _ := downloads(t, m.manager(t.TempDir(), "1.0"), func() string { return full })
	for answers, want := range map[string]string{"gone": engines.ReasonRefused, "other": engines.ReasonUnverified} {
		m.answer(answers)
		_, err := d.Download("claude-code")
		require.NoError(t, err)
		assert.Equal(t, want, settled(t, d).Failure, answers)
	}

	asked := m.asked.Load()
	full = "the disk is too full"
	e, err := d.Download("claude-code")
	require.NoError(t, err)
	assert.Equal(t, engines.ReasonNoSpace, e.Failure)
	assert.Equal(t, asked, m.asked.Load())

	full = ""
	m.answer("stall")
	started(t, d)
	d.NoRoom(false)
	assert.NotNil(t, theEngine(t, d).Download)
	d.NoRoom(true)
	assert.Equal(t, engines.ReasonNoSpace, settled(t, d).Failure)
}

// A later release's version is fetched of an engine a person asked for before, and of no other.
func TestResumeFetchesTheLaterVersionOfWhatWasAskedFor(t *testing.T) {
	m := newEngineMaker(t)
	dir := t.TempDir()
	untouched, _ := downloads(t, m.manager(dir, "1.0"), nil)
	untouched.Resume()
	assert.Nil(t, theEngine(t, untouched).Download)
	assert.Zero(t, m.asked.Load())
	require.NoError(t, m.manager(dir, "1.0").Install(t.Context(), "claude-code", nil))

	d, _ := downloads(t, m.manager(dir, "2.0"), nil)
	d.Resume()
	assert.Equal(t, "2.0", settled(t, d).Installed)
	require.Eventually(t, func() bool {
		left, err := os.ReadDir(filepath.Join(dir, "claude-code"))
		return err == nil && len(left) == 1
	}, 10*time.Second, time.Millisecond)
}

// Each version of claude-code dir holds.
func versions(t *testing.T, dir string) int {
	t.Helper()
	left, err := os.ReadDir(filepath.Join(dir, "claude-code"))
	require.NoError(t, err)

	return len(left)
}

// A new version that could not be had is asked for again by itself, and the old one stays until it is.
func TestANewVersionThatCouldNotBeHadIsAskedForAgain(t *testing.T) {
	m := newEngineMaker(t)
	dir := t.TempDir()
	require.NoError(t, m.manager(dir, "1.0").Install(t.Context(), "claude-code", nil))
	m.answer("gone")
	d, _ := downloads(t, m.manager(dir, "2.0"), nil)
	daemon.SetEngineRounds(d, time.Millisecond, 4*time.Millisecond)
	d.Resume()
	require.Eventually(t, func() bool { return m.asked.Load() > 2 }, 10*time.Second, time.Millisecond)
	assert.Equal(t, "1.0", theEngine(t, d).Installed)

	m.answer("")
	require.Eventually(t, func() bool { return theEngine(t, d).Installed == "2.0" }, 10*time.Second, time.Millisecond)
}

// What a person cancelled is not begun again by itself.
func TestACancelledNewVersionIsNotAskedForAgain(t *testing.T) {
	m := newEngineMaker(t)
	dir := t.TempDir()
	require.NoError(t, m.manager(dir, "1.0").Install(t.Context(), "claude-code", nil))
	m.answer("stall")
	d, _ := downloads(t, m.manager(dir, "2.0"), nil)
	daemon.SetEngineRounds(d, time.Millisecond, time.Millisecond)
	d.Resume()
	require.Eventually(t, func() bool { return m.asked.Load() == 2 }, 10*time.Second, time.Millisecond)
	_, err := d.Cancel("claude-code")
	require.NoError(t, err)

	time.Sleep(50 * time.Millisecond)
	assert.EqualValues(t, 2, m.asked.Load())
}

// An old version a run goes on with is left, and removed once the run has ended.
func TestAnOldVersionGoesWhenTheRunOnItEnds(t *testing.T) {
	m := newEngineMaker(t)
	dir := t.TempDir()
	old := m.manager(dir, "1.0")
	require.NoError(t, old.Install(t.Context(), "claude-code", nil))
	found, ok := old.Installed("claude-code")
	require.True(t, ok)
	var running atomic.Bool
	running.Store(true)
	d, told := downloads(t, m.manager(dir, "2.0"), nil, func() ([]string, bool) {
		if running.Load() {
			return []string{found.Programs["claude"]}, true
		}
		return nil, true
	})
	daemon.SetEngineRounds(d, time.Millisecond, time.Millisecond)
	d.Resume()
	require.Eventually(t, func() bool { return len(told()) == 1 }, 10*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, 2, versions(t, dir))

	running.Store(false)
	require.Eventually(t, func() bool { return versions(t, dir) == 1 }, 10*time.Second, time.Millisecond)
}

// While a run cannot say which files it was given, such as one taken over from another version of
// garam-bot, no version is removed.
func TestNoVersionGoesWhileARunDoesNotSayWhatItUses(t *testing.T) {
	m := newEngineMaker(t)
	dir := t.TempDir()
	require.NoError(t, m.manager(dir, "1.0").Install(t.Context(), "claude-code", nil))
	var told atomic.Bool
	d, fetched := downloads(t, m.manager(dir, "2.0"), nil, func() ([]string, bool) { return nil, told.Load() })
	daemon.SetEngineRounds(d, time.Millisecond, time.Millisecond)
	d.Resume()
	require.Eventually(t, func() bool { return len(fetched()) == 1 }, 10*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, 2, versions(t, dir))

	told.Store(true)
	require.Eventually(t, func() bool { return versions(t, dir) == 1 }, 10*time.Second, time.Millisecond)
}
