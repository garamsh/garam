//go:build linux

package bridge_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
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
			Addresses: func() ([]netip.Prefix, error) {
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
			Memory: func() (bridge.Memory, error) { return bridge.Memory{Total: 8 << 30, Available: 3 << 30}, nil },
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

	mu.Lock()
	has = nil
	mu.Unlock()
	networks([]string{}...)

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
			Addresses: func() ([]netip.Prefix, error) { return nil, nil },
			Memory:    func() (bridge.Memory, error) { return bridge.Memory{}, errors.New("the system does not say") },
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
func TestFiles_CountsHowLongAnAnswerTook(t *testing.T) {
	dir := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(dir, t.TempDir())})
	c, err := b.Dial(t.Context(), bridge.Lists)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	const said = `{"networks":["192.0.2.7/24"]}`
	for _, words := range []string{bridge.PCAddresses + "\n", fmt.Sprintf("1 %d\n%s", len(said), said)} {
		_, err = io.WriteString(c, words)
		require.NoError(t, err)
		_, err = io.ReadFull(c, make([]byte, 1))
		require.NoError(t, err)
		if words[0] == 'p' {
			time.Sleep(2 * time.Second)
		}
	}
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
	} {
		for _, content := range all {
			require.Error(t, b.Put(t.Context(), name, []byte(content)), content)
		}
	}
	assert.Empty(t, names(t, dir))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte(`{"networks":[]}`)))
	require.NoError(t, b.Put(t.Context(), bridge.PCMemory, []byte(`{"total":2,"available":1}`)))
	require.NoError(t, b.Remove(t.Context(), bridge.PCAddresses), "as before the PC sleeps")
	assert.Equal(t, []string{bridge.PCMemory}, names(t, dir))
}
