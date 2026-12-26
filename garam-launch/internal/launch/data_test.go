package launch_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/launch"
	"github.com/garamsh/garam/lib/versions"
)

// paths are the files a part's data is of here: one that is written into
// as a database is, and one that is replaced.
func (p *pc) paths(part launch.Part) (first, second string) {
	if part == launch.App {
		return filepath.Join(p.places.AppData, "hub.db"), filepath.Join(p.places.AppData, "cowork", "page.cw")
	}
	return filepath.Join(p.places.DaemonData, "state.json"), filepath.Join(p.places.DaemonData, "messages", "bot", "1.json")
}

// write writes the part's data as its program does.
func (p *pc) write(part launch.Part, content string) {
	p.t.Helper()
	first, second := p.paths(part)
	require.NoError(p.t, os.MkdirAll(filepath.Dir(second), 0o700))
	if part == launch.App {
		require.NoError(p.t, os.WriteFile(first, []byte(content), 0o600))
	} else {
		p.replace(first, content)
	}
	p.replace(second, content)
}

func (p *pc) replace(path, content string) {
	p.t.Helper()
	require.NoError(p.t, os.WriteFile(path+".tmp", []byte(content), 0o600))
	require.NoError(p.t, os.Rename(path+".tmp", path))
}

func (p *pc) read(part launch.Part) string {
	p.t.Helper()
	first, second := p.paths(part)
	return content(p.t, first) + ", " + content(p.t, second)
}

func content(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // the test's
	if errors.Is(err, fs.ErrNotExist) {
		return "none"
	}
	require.NoError(t, err)
	return string(raw)
}

var parts = []launch.Part{launch.App, launch.Daemon}

func TestData_OfAVersionThatWasNeverReadyIsPutBack(t *testing.T) {
	for _, part := range parts {
		t.Run(string(part), func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0")
			p.start(part).pass()
			p.write(part, "as 1.0.0 left it")
			// Another file of the part's folder is nobody's business here.
			other := filepath.Join(p.places.DaemonData, "logins")
			require.NoError(t, os.WriteFile(other, []byte("a login"), 0o600))
			p.press(part, "1.1.0")

			for range 2 {
				r := p.start(part)
				assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(part), "a second start goes on")
				p.write(part, "half migrated")
				r.die()
				if len(p.state().App.Refused)+len(p.state().Daemon.Refused) == 0 {
					p.write(part, "as 1.0.0 left it")
				}
			}
			p.write(part, "half migrated")
			require.NoError(t, os.WriteFile(other, []byte("a renewed login"), 0o600))
			assert.Equal(t, "1.0.0", p.start(part).Version)
			assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(part))
			assert.Equal(t, "a renewed login", content(t, other))
			assert.Empty(t, p.kept(part))
			assert.Empty(t, names(t, filepath.Join(p.places.State, string(part), "copies")))
			assert.NoDirExists(t, filepath.Join(p.places.State, string(part), "undone"))
		})
	}
}

func (p *pc) kept(part launch.Part) []launch.Kept {
	s := p.state()
	if part == launch.App {
		return s.App.Kept
	}
	return s.Daemon.Kept
}

func TestData_OfAVersionThatWasReadyStaysWhereTheOneBeforeReadsIt(t *testing.T) {
	for _, part := range parts {
		t.Run(string(part), func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0", forms(1, 5))
			p.start(part).pass()
			p.write(part, "as 1.0.0 left it")
			p.press(part, "1.1.0", forms(5, 6))
			for range 2 {
				p.start(part).ready().die()
				p.write(part, "since")
			}
			assert.Equal(t, "1.0.0", p.start(part).Version)
			assert.Equal(t, "since, since", p.read(part))
			assert.Empty(t, p.kept(part))
		})
	}
}

func TestData_TheOneBeforeCannotReadIsKept(t *testing.T) {
	for _, part := range parts {
		t.Run(string(part), func(t *testing.T) {
			p := newPC(t)
			p.install("1.0.0", forms(1, 4))
			p.start(part).pass()
			p.write(part, "as 1.0.0 left it")
			p.install("1.1.0", forms(5, 6))
			began := p.now
			for range 2 {
				p.start(part).ready().die()
				p.write(part, "since")
			}
			assert.Equal(t, "1.0.0", p.start(part).Version)
			assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(part))
			kept := p.kept(part)
			require.Len(t, kept, 1)
			assert.Equal(t, "1.1.0", kept[0].Version)
			assert.WithinRange(t, kept[0].From, began, kept[0].To)
			dir := filepath.Join(p.places.State, string(part), "kept", kept[0].Name)
			if part == launch.App {
				assert.Equal(t, "since", content(t, filepath.Join(dir, "desktop", "hub.db")))
			} else {
				assert.Equal(t, "since", content(t, filepath.Join(dir, "state.json")))
			}
		})
	}
}

// TestData_PastTwoVersionsOnTrial holds that the copy put back is one
// the version gone back to reads.
func TestData_PastTwoVersionsOnTrial(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0", forms(1, 4))
	p.start(launch.App).pass()
	p.write(launch.App, "as 1.0.0 left it")
	p.press(launch.App, "1.1.0", forms(5, 6))
	p.start(launch.App).ready().quit(time.Minute)
	p.write(launch.App, "as 1.1.0 left it")
	p.press(launch.App, "1.2.0", forms(6, 7))
	for range 2 {
		p.start(launch.App).die()
	}
	assert.Equal(t, "1.1.0", p.start(launch.App).Version)
	assert.Equal(t, "as 1.1.0 left it, as 1.1.0 left it", p.read(launch.App))
	assert.Empty(t, p.kept(launch.App))
	for range 2 {
		p.write(launch.App, "since")
		p.alive = map[int]bool{}
		p.start(launch.App).die()
	}
	r := p.start(launch.App)
	assert.Equal(t, "1.0.0", r.Version)
	assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(launch.App))
	assert.Len(t, p.kept(launch.App), 1, "what 1.1.0 wrote")
}

func TestData_OfAPackageThatWentDownDuringItsTrial(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0", forms(1, 4))
	p.start(launch.App).pass()
	p.write(launch.App, "as 1.0.0 left it")
	p.install("1.1.0", forms(5, 6))
	p.start(launch.App).ready().quit(time.Minute)
	p.write(launch.App, "since")
	p.install("1.0.0", forms(1, 4))
	assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(launch.App))
	assert.Len(t, p.kept(launch.App), 1)
}

func TestData_NoneBeforeIsNoneAfter(t *testing.T) {
	p := newPC(t)
	require.NoError(t, os.Remove(p.places.AppData))
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.press(launch.App, "1.1.0")
	for range 2 {
		p.start(launch.App).die()
		p.write(launch.App, "half made")
	}
	assert.Equal(t, "1.0.0", p.start(launch.App).Version)
	assert.NoDirExists(t, p.places.AppData)
}

func TestData_NotCopiedStartsNothingNew(t *testing.T) {
	p := newPC(t)
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.write(launch.App, "as 1.0.0 left it")
	p.press(launch.App, "1.1.0")
	// A disk that takes no more: the copy's folder cannot be made.
	copies := filepath.Join(p.places.State, versions.App, "copies")
	require.NoError(t, os.RemoveAll(copies))
	require.NoError(t, os.WriteFile(copies, nil, 0o600))
	r := p.start(launch.App)
	assert.Equal(t, "1.0.0", r.Version)
	r.quit(time.Hour)
	require.NoError(t, os.Remove(copies))
	assert.Equal(t, "1.1.0", p.start(launch.App).Version)
}

func TestData_AFolderThatIsALinkStaysOne(t *testing.T) {
	p := newPC(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	require.NoError(t, os.Rename(p.places.AppData, elsewhere))
	require.NoError(t, os.Symlink(elsewhere, p.places.AppData))
	p.install("1.0.0")
	p.start(launch.App).pass()
	p.write(launch.App, "as 1.0.0 left it")
	p.press(launch.App, "1.1.0")
	for range 2 {
		p.start(launch.App).die()
	}
	p.write(launch.App, "half migrated")
	p.start(launch.App)
	assert.Equal(t, "as 1.0.0 left it, as 1.0.0 left it", p.read(launch.App))
	target, err := os.Readlink(p.places.AppData)
	require.NoError(t, err)
	assert.Equal(t, elsewhere, target)
}

// powerOff is a loss of power in the middle of a start.
type powerOff struct{}

// cut starts the part and cuts it off after its nth step. It answers
// false where the start had fewer.
func (p *pc) cut(part launch.Part, nth int) (was bool) {
	steps := 0
	p.after = func() {
		if steps++; steps == nth {
			panic(powerOff{})
		}
	}
	defer func() {
		p.after, p.alive = nil, map[int]bool{}
		p.boot += "+"
		if r := recover(); r != nil {
			if _, ok := r.(powerOff); !ok {
				panic(r)
			}
			was = true
		}
	}()
	_, err := p.launcher().Start(part)
	require.NoError(p.t, err)
	return false
}

// TestData_SurvivesALossOfPowerAfterEveryStep cuts the launcher off
// after each step of a version's first start and of going back, once and
// twice, and holds that the next start runs a version on data it reads.
func TestData_SurvivesALossOfPowerAfterEveryStep(t *testing.T) {
	setup := func(t *testing.T, part launch.Part) *pc {
		p := newPC(t)
		p.install("1.0.0", forms(1, 4))
		p.start(part).pass()
		p.write(part, "old")
		p.press(part, "1.1.0", forms(5, 6))
		return p
	}
	// every calls try with each step there is, cut once and twice.
	every := func(t *testing.T, least int, try func(nth, times int) bool) {
		nth := 1
		for ; try(nth, 1); nth++ {
			try(nth, 2)
		}
		assert.Greater(t, nth, least, "the steps are not cut")
	}
	for _, part := range parts {
		t.Run(string(part)+", first start", func(t *testing.T) {
			every(t, 2, func(nth, times int) bool {
				p := setup(t, part)
				was := false
				for range times {
					was = p.cut(part, nth)
				}
				p.start(part)
				assert.Equal(t, "old, old", p.read(part), "cut %d times after step %d", times, nth)
				return was
			})
		})
		for _, ready := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, going back, ready once is %t", part, ready), func(t *testing.T) {
				every(t, 5, func(nth, times int) bool {
					p := setup(t, part)
					for range 2 {
						r := p.start(part)
						p.write(part, "new")
						if ready {
							r.ready()
						}
						r.die()
					}
					was := p.cut(part, nth)
					if times == 2 {
						p.cut(part, nth)
					}
					assert.Equal(t, "1.0.0", p.start(part).Version)
					assert.Equal(t, "old, old", p.read(part), "cut %d times after step %d", times, nth)
					if ready {
						assert.Len(t, p.kept(part), 1)
					}
					return was
				})
			})
		}
	}
}
