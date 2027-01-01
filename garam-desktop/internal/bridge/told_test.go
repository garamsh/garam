//go:build linux

package bridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// told is a file that the PC tells of itself in, as its readers take it
// (bot/internal/pctold).
type told struct {
	Until, Wall      float64
	Networks         []string
	Total, Available uint64
}

// says is content as the PC says it when its clock is ahead by so much.
func says(content string, ahead time.Duration) []byte {
	return fmt.Appendf(nil, `{"pc":%f,"told":%s}`, time.Now().Add(ahead).Sub(time.Unix(0, 0)).Seconds(), content)
}

// own are the addresses of a PC on no network.
var own = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8")}

func readTold(t *testing.T, path string) (f told, left time.Duration) {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a test's own
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &f), string(raw))
	raw, err = os.ReadFile("/proc/uptime")
	require.NoError(t, err)
	var up float64
	_, err = fmt.Sscan(string(raw), &up)
	require.NoError(t, err)
	left = time.Duration((f.Until - up) * float64(time.Second))
	assert.InDelta(t, left.Seconds(), f.Wall-float64(time.Now().UnixNano())/1e9, 0.2, "its two clocks agree")
	return f, left
}

func TestTell_TellsAtOnceAndOnAChange(t *testing.T) {
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	var mu sync.Mutex
	has := []string{"192.0.2.7/24", "::ffff:198.51.100.1/120", "fe80::1%en0/64", "2001:db8::5/64", "192.0.2.7/24"}
	var unread error
	over := make(chan struct{})
	go func() {
		defer close(over)
		b.Tell(t.Context(), bridge.Told{
			Addresses: func(context.Context) ([]netip.Prefix, error) {
				mu.Lock()
				defer mu.Unlock()
				var all []netip.Prefix
				for _, n := range has {
					if n == "fe80::1%en0/64" {
						all = append(all, netip.PrefixFrom(netip.MustParseAddr("fe80::1%en0"), 64))
						continue
					}
					all = append(all, netip.MustParsePrefix(n))
				}
				return all, unread
			},
			Memory: func(context.Context) (bridge.Memory, error) {
				return bridge.Memory{Total: 8 << 30, Available: 3 << 30}, nil
			},
			Disk: func(context.Context) (bridge.Disk, error) { return bridge.Disk{Free: 7 << 30, Full: true}, nil },
		})
	}()
	at := filepath.Join(dir, bridge.PCAddresses)
	networks := func(want ...string) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			raw, err := os.ReadFile(at) //nolint:gosec // a test's own
			if !assert.NoError(c, err) {
				return
			}
			var f told
			assert.NoError(c, json.Unmarshal(raw, &f))
			assert.Equal(c, want, f.Networks)
		}, 5*time.Second, 10*time.Millisecond)
	}
	networks("192.0.2.7/24", "198.51.100.1/24", "2001:db8::5/64", "fe80::1/64")
	_, left := readTold(t, at)
	assert.InDelta(t, 30, left.Seconds(), 1.5)
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(dir, bridge.PCMemory)); return err == nil }, 5*time.Second, 10*time.Millisecond)
	memory, left := readTold(t, filepath.Join(dir, bridge.PCMemory))
	assert.Equal(t, []uint64{8 << 30, 3 << 30}, []uint64{memory.Total, memory.Available})
	assert.InDelta(t, 30, left.Seconds(), 6)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		raw, err := os.ReadFile(filepath.Join(dir, bridge.PCDisk)) //nolint:gosec // a test's own
		if assert.NoError(c, err) {
			assert.Contains(c, string(raw), `"free":7516192768`)
			assert.Contains(c, string(raw), `"full":true`)
		}
	}, 5*time.Second, 10*time.Millisecond)

	mu.Lock()
	has = []string{"198.51.100.9/24"}
	mu.Unlock()
	networks("198.51.100.9/24")

	mu.Lock()
	unread = errors.New("the system does not say")
	mu.Unlock()
	before, err := os.ReadFile(at) //nolint:gosec // a test's own
	require.NoError(t, err)
	time.Sleep(1500 * time.Millisecond)
	after, err := os.ReadFile(at) //nolint:gosec // a test's own
	require.NoError(t, err)
	assert.Equal(t, before, after, "what cannot be read is not told")

	require.NoError(t, b.Close())
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on without the bridge")
	}
}

func TestTell_TellsAgainWhatDidNotChange(t *testing.T) {
	t.Cleanup(bridge.SetTellAddresses(2 * time.Second))
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	over := make(chan struct{})
	go func() {
		defer close(over)
		b.Tell(t.Context(), bridge.Told{
			Addresses: func(context.Context) ([]netip.Prefix, error) { return own, nil },
			Memory: func(context.Context) (bridge.Memory, error) {
				return bridge.Memory{}, errors.New("the system does not say")
			},
		})
	}()
	until := func() float64 {
		raw, _ := os.ReadFile(filepath.Join(dir, bridge.PCAddresses)) //nolint:gosec // a test's own
		var f told
		_ = json.Unmarshal(raw, &f)
		return f.Until
	}
	require.Eventually(t, func() bool { return until() > 0 }, 5*time.Second, 10*time.Millisecond)
	first := until()
	require.Eventually(t, func() bool { return until() > first }, 5*time.Second, 10*time.Millisecond)
	assert.InDelta(t, 2, until()-first, 1.2)
	assert.Equal(t, []string{bridge.PCAddresses}, names(t, dir), "the memory cannot be read")
	require.NoError(t, b.Close())
	<-over
}

// What the PC says is as old as the question at most: the time its answer
// takes is not added to how long it holds.
// slow has a PC whose clock is ahead by so much take two seconds to answer,
// and says whether the Linux took it.
func slow(t *testing.T, dir string, ahead time.Duration) bool {
	t.Helper()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	c, err := b.Dial(t.Context(), bridge.Lists)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	say := func(words string) string {
		_, err := io.WriteString(c, words)
		require.NoError(t, err)
		answer := make([]byte, 1)
		_, err = io.ReadFull(c, answer)
		require.NoError(t, err)
		return string(answer)
	}
	require.Equal(t, "+", say(bridge.PCAddresses+"\n"))
	time.Sleep(2 * time.Second)
	said := says(`{"networks":["192.0.2.7/24"]}`, ahead)
	return say(fmt.Sprintf("1 %d\n%s", len(said), said)) == "+"
}

func TestFiles_ComparesTheClockAsTheAnswerComes(t *testing.T) {
	t.Parallel()
	for ahead, want := range map[time.Duration]bool{4 * time.Second: true, -6 * time.Second: false} {
		t.Run(ahead.String(), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, slow(t, t.TempDir(), ahead))
		})
	}
}

func TestFiles_CountsHowLongAnAnswerTook(t *testing.T) {
	dir := t.TempDir()
	require.True(t, slow(t, dir, 0))
	_, left := readTold(t, filepath.Join(dir, bridge.PCAddresses))
	assert.Less(t, left, 28100*time.Millisecond)
	assert.Greater(t, left, 25*time.Second)
}

func TestFiles_TakesNothingElseOfThePC(t *testing.T) {
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	for name, all := range map[string][]string{
		bridge.PCAddresses: {``, `[]`, `{}`, `null`, `{"networks":null}`, `{"networks":[],"until":9e9}`, `{"networks":[]}{}`, `{"total":2,"available":1}`},
		bridge.PCMemory:    {``, `{}`, `{"total":0,"available":0}`, `{"total":1,"available":2}`, `{"total":-1,"available":0}`, `{"total":2,"available":1,"wall":1}`},
		bridge.PCDisk:      {``, `{}`, `{"free":-1}`, `{"free":null}`, `{"free":1,"until":9e9}`},
	} {
		for _, content := range all {
			require.Error(t, b.Put(t.Context(), name, says(content, 0)), content)
		}
	}
	require.Error(t, b.Put(t.Context(), bridge.PCAddresses, []byte(`{"networks":[]}`)), "with no time")
	more := append(says(`{"networks":[]}`, 0), "{}"...)
	require.Error(t, b.Put(t.Context(), bridge.PCAddresses, more), "with something after it")
	assert.Empty(t, names(t, dir))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, says(`{"networks":[]}`, 0)))
	require.NoError(t, b.Put(t.Context(), bridge.PCMemory, says(`{"total":2,"available":1}`, 0)))
	require.NoError(t, b.Remove(t.Context(), bridge.PCAddresses), "as before the PC sleeps")
	assert.Equal(t, []string{bridge.PCMemory}, names(t, dir))
}

// A Linux whose clock stood still while the PC slept reaches nothing until
// its clock is set.
func TestFiles_TakesNothingFromAPCOfAnotherTime(t *testing.T) {
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	for _, ahead := range []time.Duration{time.Hour, 6 * time.Second, -6 * time.Second, 1 << 62} {
		require.ErrorIs(t, b.Put(t.Context(), bridge.PCAddresses, says(`{"networks":[]}`, ahead)), bridge.ErrNotTaken, ahead)
	}
	assert.Empty(t, names(t, dir))
	for _, ahead := range []time.Duration{3 * time.Second, -3 * time.Second} {
		require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, says(`{"networks":[]}`, ahead)), ahead)
	}
}

func TestTell_GoesOnOnceTheLinuxsClockIsSet(t *testing.T) {
	var behind atomic.Int64
	behind.Store(int64(time.Hour))
	t.Cleanup(bridge.SetWall(func() time.Duration { return time.Duration(behind.Load()) }))
	_, holds := tells(t, bridge.Told{
		Addresses: func(context.Context) ([]netip.Prefix, error) { return own, nil },
		Memory:    unknown,
	})
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, holds())
	behind.Store(0)
	soon(t, "the addresses are told", func() bool { return holds() != "" })
}

// tells has a bridge tell what t says, and answers what the Linux holds of
// the addresses, "" for none.
func tells(t *testing.T, say bridge.Told) (b *bridge.Bridge, holds func() string) {
	t.Helper()
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ = join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	over := make(chan struct{})
	go func() { defer close(over); b.Tell(context.Background(), say) }()
	t.Cleanup(func() { _ = b.Close(); <-over })
	return b, func() string {
		raw, _ := os.ReadFile(filepath.Join(dir, bridge.PCAddresses)) //nolint:gosec // a test's own
		return string(raw)
	}
}

func soon(t *testing.T, what string, is func() bool) {
	t.Helper()
	require.Eventually(t, is, 5*time.Second, 10*time.Millisecond, what)
}

func unknown(context.Context) (bridge.Memory, error) {
	return bridge.Memory{}, errors.New("the system does not say")
}

// Neither thing waits for the other, and neither for ever.
func TestTell_TellsTheAddressesWhileTheMemoryIsNotRead(t *testing.T) {
	stuck := make(chan struct{})
	defer close(stuck)
	_, holds := tells(t, bridge.Told{
		Addresses: func(context.Context) ([]netip.Prefix, error) { return own, nil },
		Memory:    func(context.Context) (bridge.Memory, error) { <-stuck; return bridge.Memory{}, nil },
	})
	soon(t, "the addresses are told", func() bool { return holds() != "" })
}

func TestTell_ReadsAgainWhatTookTooLong(t *testing.T) {
	t.Cleanup(bridge.SetTellWait(200 * time.Millisecond))
	var reads atomic.Int32
	_, holds := tells(t, bridge.Told{Memory: unknown, Addresses: func(ctx context.Context) ([]netip.Prefix, error) {
		if reads.Add(1) == 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return own, nil
	}})
	soon(t, "they are told the next time", func() bool { return holds() != "" })
}

// None at all is what a reader answers that missed them.
func TestTell_TellsNoEmptyListOfAddresses(t *testing.T) {
	var reads atomic.Int32
	_, holds := tells(t, bridge.Told{Memory: unknown, Addresses: func(context.Context) ([]netip.Prefix, error) {
		reads.Add(1)
		return nil, nil
	}})
	soon(t, "they are read", func() bool { return reads.Load() > 0 })
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, holds())
}

func TestTell_TriesLessOftenWhatFails(t *testing.T) {
	var reads atomic.Int32
	tells(t, bridge.Told{Memory: unknown, Addresses: func(context.Context) ([]netip.Prefix, error) {
		reads.Add(1)
		return nil, errors.New("the system does not say")
	}})
	time.Sleep(5500 * time.Millisecond)
	assert.EqualValues(t, 2, reads.Load(), "at once and after two seconds, and then after four")
}

// The PC sleeps with nothing told, and it is told as it wakes.
func TestPause_TakesTheAddressesBackUntilResume(t *testing.T) {
	var reads atomic.Int32
	var still atomic.Bool
	var hold atomic.Pointer[chan struct{}]
	reading := make(chan struct{}, 1)
	b, holds := tells(t, bridge.Told{Memory: unknown, Addresses: func(context.Context) ([]netip.Prefix, error) {
		if wait := hold.Load(); wait != nil {
			reading <- struct{}{}
			<-*wait
		}
		if still.Load() {
			return own, nil
		}
		// Each reading is a change.
		return []netip.Prefix{netip.PrefixFrom(netip.AddrFrom4([4]byte{198, 51, 100, byte(reads.Add(1))}), 24)}, nil
	}})
	soon(t, "it is told", func() bool { return holds() != "" })
	require.NoError(t, b.Pause(t.Context()))
	assert.Empty(t, holds())
	time.Sleep(1500 * time.Millisecond)
	assert.Empty(t, holds(), "nothing is told meanwhile")
	require.NoError(t, b.Pause(t.Context()), "twice")
	b.Resume()
	require.Eventually(t, func() bool { return holds() != "" }, 500*time.Millisecond, 5*time.Millisecond, "at once")

	// What is read as the pause begins comes too late.
	wait := make(chan struct{})
	hold.Store(&wait)
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		t.Fatal("it is not read again")
	}
	require.NoError(t, b.Pause(t.Context()))
	hold.Store(nil)
	close(wait)
	time.Sleep(500 * time.Millisecond)
	assert.Empty(t, holds())
	b.Resume()
	soon(t, "it is told again", func() bool { return holds() != "" })

	// A pause that is over before Tell looks is no less of one, also where
	// nothing changed.
	still.Store(true)
	soon(t, "the last is told", func() bool { return strings.Contains(holds(), own[0].String()) })
	time.Sleep(1200 * time.Millisecond)
	require.NoError(t, b.Pause(t.Context()))
	b.Resume()
	require.Eventually(t, func() bool { return holds() != "" }, 500*time.Millisecond, 5*time.Millisecond, "at once")
}

func TestPause_AsksTheLinuxForNothingMeanwhile(t *testing.T) {
	var asked atomic.Int32
	files := bridge.Files(t.TempDir(), t.TempDir())
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: func(ctx context.Context, c net.Conn) error {
		asked.Add(1)
		return files(ctx, c)
	}})
	require.NoError(t, b.Pause(t.Context()))
	over := make(chan struct{})
	go func() {
		defer close(over)
		b.Tell(context.Background(), bridge.Told{Memory: unknown, Addresses: func(context.Context) ([]netip.Prefix, error) { return own, nil }})
	}()
	t.Cleanup(func() { _ = b.Close(); <-over })
	time.Sleep(300 * time.Millisecond)
	assert.Equal(t, int32(1), asked.Load(), "the pause's own alone")
	b.Resume()
	soon(t, "it is told", func() bool { return asked.Load() > 1 })
}

// A PC that slept, or whose clock was set, tells at once what did not
// change: how long ago it last did is not known.
func TestTell_TellsAgainWhereThePCsClockWentOnOrBack(t *testing.T) {
	t.Cleanup(bridge.SetTellAddresses(3 * time.Second))
	var ahead atomic.Int64
	t.Cleanup(bridge.SetWall(func() time.Duration { return time.Duration(ahead.Load()) }))
	_, holds := tells(t, bridge.Told{Memory: unknown, Addresses: func(context.Context) ([]netip.Prefix, error) { return own, nil }})
	soon(t, "it is told", func() bool { return holds() != "" })
	for _, jump := range []time.Duration{4 * time.Second, -8 * time.Second} {
		before := holds()
		time.Sleep(1200 * time.Millisecond)
		require.Equal(t, before, holds(), "it did not change")
		ahead.Add(int64(jump))
		require.Eventually(t, func() bool { return holds() != before }, 1500*time.Millisecond, 10*time.Millisecond, jump)
	}
}
