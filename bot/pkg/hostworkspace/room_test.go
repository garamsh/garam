package hostworkspace

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRoom is a wait for room on the numbers of a 32 GiB PC, over readings
// the test sets.
type testRoom struct {
	*Room
	path            string
	used, available atomic.Uint64
}

func newTestRoom(t *testing.T, set func(*Room)) *testRoom {
	t.Helper()
	r := &testRoom{path: filepath.Join(t.TempDir(), "room.sock")}
	r.available.Store(32 * gib)
	r.Room = NewRoom(fixed(PCLimits(32*gib, 12)), RoomReadings{
		Used:      func() (uint64, error) { return r.used.Load(), nil },
		Available: func() (uint64, error) { return r.available.Load(), nil },
	}, slog.New(slog.DiscardHandler))
	r.look = 10 * time.Millisecond
	if set != nil {
		set(r.Room)
	}
	require.NoError(t, r.Serve(t.Context(), r.path))

	return r
}

// runner is one command's connection, as a runner holds it.
type roomRunner struct {
	conn  net.Conn
	lines chan string
}

func (r *testRoom) ask(t *testing.T, kind string, bytes uint64, from string) roomRunner {
	t.Helper()
	conn, err := net.Dial("unix", r.path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = io.WriteString(conn, kind+" "+strconv.FormatUint(bytes, 10)+" "+from+"\n")
	require.NoError(t, err)
	lines := make(chan string, 8)
	go func() {
		defer close(lines)
		for in := bufio.NewScanner(conn); in.Scan(); {
			lines <- in.Text()
		}
	}()

	return roomRunner{conn: conn, lines: lines}
}

func (r roomRunner) answer(t *testing.T) string {
	t.Helper()
	select {
	case line := <-r.lines:
		return line
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
		return ""
	}
}

// waits holds that no answer comes for a while.
func (r roomRunner) waits(t *testing.T) {
	t.Helper()
	select {
	case line := <-r.lines:
		t.Fatalf("answered %q", line)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestRoom_TwentyShortCommandsOfA32GiBPCAreNeitherHeldNorRefused(t *testing.T) {
	r := newTestRoom(t, nil)
	r.used.Store(4 * gib)

	for range 20 {
		assert.Equal(t, roomGo, r.ask(t, roomUsual, 3*gib, roomNone).answer(t))
	}
}

func TestRoom_TwoCommandsThatDoNotFitTogetherRunOneAfterTheOther(t *testing.T) {
	r := newTestRoom(t, nil)
	// 16 GiB for all Bots: 9 are in use, so one of 6 fits.
	r.used.Store(9 * gib)
	first := r.ask(t, roomBig, 6*gib, roomNone)
	require.Equal(t, roomGo, first.answer(t))

	second := r.ask(t, roomBig, 6*gib, roomNone)

	said := second.answer(t)
	assert.Contains(t, said, "waiting for memory: the command needs 6 GiB")
	assert.Contains(t, said, "in the background")
	second.waits(t)
	require.NoError(t, first.conn.Close())
	assert.Equal(t, roomGo, second.answer(t))
}

func TestRoom_AUsualCommandWaitsForTheReserveAndIsNotRunPastItsWait(t *testing.T) {
	r := newTestRoom(t, func(room *Room) { room.usualWaits = 200 * time.Millisecond })
	require.Equal(t, roomGo, r.ask(t, roomUsual, 3*gib, roomNone).answer(t))
	// The reserve of a 32 GiB PC is 4 GiB, and one just started counts.
	r.available.Store(4*gib + gib)

	said := r.ask(t, roomUsual, 3*gib, roomNone).answer(t)

	assert.True(t, strings.HasPrefix(said, roomNo), said)
	assert.Contains(t, said, "try again later")
	r.available.Store(4*gib + gib + 1)
	assert.Equal(t, roomGo, r.ask(t, roomUsual, 3*gib, roomNone).answer(t), "control: a byte more and it starts")
}

func TestRoom_AnyStartsWhereNoCommandRuns(t *testing.T) {
	r := newTestRoom(t, nil)
	r.available.Store(0)

	only := r.ask(t, roomBig, 8*gib, roomNone)

	assert.Equal(t, roomGo, only.answer(t))
	next := r.ask(t, roomUsual, 3*gib, roomNone)
	next.waits(t)
	require.NoError(t, only.conn.Close())
	assert.Equal(t, roomGo, next.answer(t))
}

func TestRoom_BigOnesWaitInTurnAndHoldBackNoUsualOne(t *testing.T) {
	r := newTestRoom(t, nil)
	r.used.Store(9 * gib)
	running := r.ask(t, roomBig, 6*gib, roomNone)
	require.Equal(t, roomGo, running.answer(t))
	first := r.ask(t, roomBig, 6*gib, roomNone)
	require.Contains(t, first.answer(t), "waiting")
	// It would fit, and waits behind the first.
	second := r.ask(t, roomBig, gib, roomNone)
	require.Contains(t, second.answer(t), "asked before it")

	assert.Equal(t, roomGo, r.ask(t, roomUsual, 3*gib, roomNone).answer(t))
	second.waits(t)
}

func TestRoom_NoneStartsWhereItIsRefusedOutrightTheOnlyOneAndOneThatWaitsAmongThem(t *testing.T) {
	var refused atomic.Bool
	r := newTestRoom(t, func(room *Room) {
		room.read.Refuses = func() string {
			if refused.Load() {
				return "the disk is full"
			}
			return ""
		}
	})
	r.used.Store(9 * gib)
	running := r.ask(t, roomBig, 6*gib, roomNone)
	require.Equal(t, roomGo, running.answer(t))
	waiting := r.ask(t, roomBig, 6*gib, roomNone)
	require.Contains(t, waiting.answer(t), "waiting")

	refused.Store(true)

	assert.Equal(t, roomNo+"the disk is full; it was not run", waiting.answer(t))
	require.NoError(t, running.conn.Close())
	assert.Equal(t, roomNo+"the disk is full; it was not run", r.ask(t, roomUsual, gib, roomNone).answer(t))
	refused.Store(false)
	assert.Equal(t, roomGo, r.ask(t, roomUsual, gib, roomNone).answer(t), "control: one starts once none is refused")
}

func TestRoom_ACommandCountsNoFurtherOnceItsTimeIsUp(t *testing.T) {
	var passed atomic.Int64
	start := time.Now()
	r := newTestRoom(t, func(room *Room) {
		room.now = func() time.Time { return start.Add(time.Duration(passed.Load())) }
	})
	r.used.Store(9 * gib)
	require.Equal(t, roomGo, r.ask(t, roomBig, 6*gib, roomNone).answer(t))
	next := r.ask(t, roomBig, 6*gib, roomNone)
	require.Contains(t, next.answer(t), "waiting")
	passed.Store(int64(bigCounts - time.Second))
	next.waits(t)

	passed.Store(int64(bigCounts))

	assert.Equal(t, roomGo, next.answer(t))
}

func TestRoom_ABigCommandCountsWhatItHasYetToTake(t *testing.T) {
	group := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(group, "memory.current"), []byte(strconv.FormatUint(4*gib, 10)+"\n"), 0o600))
	r := newTestRoom(t, nil)
	// 4 GiB of the 13 in use are the first command's own.
	r.used.Store(13 * gib)
	r.available.Store(32 * gib)
	first := r.ask(t, roomBig, 4*gib, roomNone)
	require.Equal(t, roomGo, first.answer(t))
	next := r.ask(t, roomBig, 3*gib, roomNone)
	require.Contains(t, next.answer(t), "waiting", "control: nothing is held yet")

	_, err := io.WriteString(first.conn, roomAt+group+"\n")
	require.NoError(t, err)

	assert.Equal(t, roomGo, next.answer(t))
}

func TestRoom_ACommandThatAsksForABigOneDoesNotKeepItWaiting(t *testing.T) {
	r := newTestRoom(t, nil)
	r.available.Store(0)
	outer := r.ask(t, roomUsual, 3*gib, roomNone)
	require.Equal(t, roomGo, outer.answer(t))
	_, err := io.WriteString(outer.conn, roomAt+"/g/command-1\n")
	require.NoError(t, err)
	other := r.ask(t, roomBig, 8*gib, roomNone)
	require.Contains(t, other.answer(t), "waiting", "control: another's waits")
	require.NoError(t, other.conn.Close())

	inner := r.ask(t, roomBig, 8*gib, "/g/command-1")

	for {
		if said := inner.answer(t); said == roomGo {
			return
		}
	}
}

// fixed are limits nobody changes.
func fixed(limits Limits) func() Limits { return func() Limits { return limits } }

// Every look asks the limits, so that one the owner set is followed at once
// (PLACE-4).
func TestRoom_ALimitSetIsFollowedAtTheNextLook(t *testing.T) {
	var all atomic.Uint64
	all.Store(16 * gib)
	room := NewRoom(func() Limits { return PCLimitsOf(32*gib, 12, all.Load()) }, RoomReadings{
		Used:      func() (uint64, error) { return 3 * gib, nil },
		Available: func() (uint64, error) { return 32 * gib, nil },
	}, slog.New(slog.DiscardHandler))

	_, ok := room.fits(gib)
	assert.True(t, ok)

	all.Store(3 * gib)
	_, ok = room.fits(gib)
	assert.False(t, ok)
}

func TestPCLimitsOf_NoCeilingPassesThatOfAllBots(t *testing.T) {
	got := PCLimitsOf(32*gib, 12, 2*gib)

	assert.Equal(t, 2*gib, got.Bot.Memory)
	assert.Equal(t, 2*gib, got.Command.Memory)
	assert.Equal(t, 2*gib, got.Big.Memory)
	assert.Equal(t, gib, got.Conversation)
	assert.Equal(t, PCLimits(32*gib, 12).Reserve, got.Reserve)
}
