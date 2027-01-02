package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// rig is a holder whose program writes into its folder's log when it starts and when it has ended.
type rig struct {
	t    *testing.T
	body string
	h    *holder
}

func newRig(t *testing.T, script string) *rig {
	t.Helper()
	// A socket's path has no room for t.TempDir's.
	body, err := os.MkdirTemp("", "h")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(body)) })
	log := filepath.Join(body, "log")

	return &rig{t: t, body: body, h: &holder{body: body, log: slog.New(slog.DiscardHandler), command: func(folder string) []string {
		return []string{"/bin/sh", "-c", script, "sh", log, filepath.Base(folder)[:8]}
	}}}
}

// gentle ends when it is asked to, after a while.
const gentle = `echo "start $2" >>"$1"; trap 'sleep 0.3; echo "end $2" >>"$1"; exit 0' TERM; while :; do sleep 0.02; done`

func (r *rig) keep() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.h.keep(ctx)
	}()
	stop = func() {
		cancel()
		<-done
	}
	r.t.Cleanup(stop)

	return stop
}

func (r *rig) open(name string) string {
	r.t.Helper()
	folder := conversationfolder.Of(name)
	require.NoError(r.t, os.MkdirAll(filepath.Join(r.body, folder), 0o700))
	require.NoError(r.t, conversationfolder.SetCurrent(r.body, folder))

	return filepath.Base(folder)[:8]
}

func (r *rig) lines() []string {
	raw, _ := os.ReadFile(filepath.Join(r.body, "log"))

	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func (r *rig) waits(lines ...string) {
	r.t.Helper()
	require.EventuallyWithT(r.t, func(c *assert.CollectT) { assert.Equal(c, lines, r.lines()) }, 10*time.Second, 10*time.Millisecond)
}

func TestHolder_StartsOnAnotherFolderOnlyOnceTheProgramBeforeHasEnded(t *testing.T) {
	r := newRig(t, gentle)
	stop := r.keep()
	a := r.open("a")
	r.waits("start " + a)

	b := r.open("b")
	r.waits("start "+a, "end "+a, "start "+b)
	require.NoError(t, conversationfolder.SetCurrent(r.body, ""))
	r.waits("start "+a, "end "+a, "start "+b, "end "+b)
	r.open("a")
	r.waits("start "+a, "end "+a, "start "+b, "end "+b, "start "+a)
	stop()

	assert.Equal(t, "end "+a, r.lines()[5], "the program ends with its holder")
}

func TestHolder_StartsAProgramAgainThatEndedByItself(t *testing.T) {
	r := newRig(t, `echo "start $2" >>"$1"`)
	r.keep()
	a := r.open("a")

	require.Eventually(t, func() bool { return len(r.lines()) >= 3 }, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, "start "+a, r.lines()[2])
}

func TestHolder_StartsNothingOnWhatIsNoFolderOfAConversation(t *testing.T) {
	for name, place := range map[string]func(t *testing.T, r *rig){
		"another form": func(t *testing.T, r *rig) {
			require.NoError(t, os.WriteFile(filepath.Join(r.body, conversationfolder.Hold, "current"), []byte("conversations/../elsewhere"), 0o600))
		},
		"a link": func(t *testing.T, r *rig) {
			folder := conversationfolder.Of("link")
			require.NoError(t, os.Symlink(filepath.Join(r.body, conversationfolder.Of("a")), filepath.Join(r.body, folder)))
			require.NoError(t, conversationfolder.SetCurrent(r.body, folder))
		},
		"no folder": func(t *testing.T, r *rig) {
			require.NoError(t, conversationfolder.SetCurrent(r.body, conversationfolder.Of("none")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, gentle)
			r.keep()
			a := r.open("a")
			r.waits("start " + a)

			place(t, r)
			r.waits("start "+a, "end "+a)
			time.Sleep(4 * look)

			assert.Len(t, r.lines(), 2)
			r.open("a")
			r.waits("start "+a, "end "+a, "start "+a)
		})
	}
}

// The launcher ends the parts as the core asks it to, so it is there until the core has ended.
func TestCoreEnded_WaitsUntilNobodyListensForTheCore(t *testing.T) {
	r := newRig(t, gentle)
	r.h.before = coreEnded
	r.keep()
	a := r.open("a")
	core, err := net.Listen("unix", filepath.Join(r.body, conversationfolder.Of("a"), "body.sock"))
	require.NoError(t, err)
	r.waits("start " + a)

	b := r.open("b")
	assert.Never(t, func() bool { return len(r.lines()) > 1 }, 500*time.Millisecond, 20*time.Millisecond)
	require.NoError(t, core.Close())

	r.waits("start "+a, "end "+a, "start "+b)
}
