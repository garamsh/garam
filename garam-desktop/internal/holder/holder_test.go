//go:build unix

package holder

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

const soon = 5 * time.Second

// taken is the bridge's word for a list that was put.
const taken = '+'

// linux is a Machine whose Linux is the other end of a bridge in this
// process, with a daemon that answers each line in kind.
type linux struct {
	// noDisk is a machine on a PC that has no disk of the logins.
	noDisk bool
	t      *testing.T
	// refuses is how many calls it does not answer yet.
	refuses     atomic.Int32
	start       error
	hangs       bool
	unstoppable bool
	// lateBy is after how long it says that it ended, which it had as Stop
	// was called.
	lateBy time.Duration
	// deaf is how many presses of the power button it does not hear.
	deaf atomic.Int32
	// frozen has the Linux read nothing of the bridge any more.
	frozen atomic.Bool
	// answer is what it says to the key, and "" is that it opened the disk.
	answer string
	// serves has its daemon tell which versions it serves, where it has
	// none that says no.
	serves atomic.Bool

	mu     sync.Mutex
	joined *bridge.Bridge
	asked  []string
	keys   []string
	told   chan string
	done   chan struct{}
	over   sync.Once
}

func newLinux(t *testing.T) *linux {
	return &linux{t: t, told: make(chan string, 64), done: make(chan struct{})}
}

func (l *linux) saw(what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, what)
}

func (l *linux) seen() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.asked...)
}

func (l *linux) ends() { l.over.Do(func() { close(l.done) }) }

func (l *linux) Start(context.Context) error { l.saw("start"); return l.start }

func (l *linux) Connect(ctx context.Context, port uint32) (net.Conn, error) {
	if l.refuses.Add(-1) >= 0 {
		return nil, errors.New("nobody listens yet")
	}
	pc, end := net.Pipe()
	there := &freezes{Conn: end, frozen: &l.frozen}
	if port == 478 {
		go l.takeKey(there)
		return pc, ctx.Err()
	}
	assert.Equal(l.t, uint32(bridge.Port), port)
	if !l.noDisk {
		assert.Len(l.t, l.keys, 1, "the disk is open before the bridge")
	}
	go func() {
		b, err := bridge.Join(context.Background(), there, bridge.Linux, map[string]bridge.Target{
			bridge.Daemon: func(_ context.Context, c net.Conn) error {
				said := bufio.NewReader(c)
				line, err := said.ReadString('\n')
				if err != nil {
					return err
				}
				if strings.HasPrefix(line, "GET ") {
					return l.versions(c, said, line)
				}
				_, err = io.WriteString(c, "the daemon heard "+line)
				return err
			},
			bridge.Lists: func(_ context.Context, c net.Conn) error {
				defer func() { _ = c.Close() }()
				said := bufio.NewReader(c)
				name, err := said.ReadString('\n')
				if err != nil {
					return err
				}
				if _, err := c.Write([]byte{taken}); err != nil {
					return err
				}
				var number, size int
				if _, err := fmt.Fscanf(said, "%d %d\n", &number, &size); err != nil {
					return err
				}
				name = strings.TrimSpace(name)
				if size < 0 {
					name = "no " + name
				}
				if _, err := io.CopyN(io.Discard, said, int64(max(size, 0))); err != nil {
					return err
				}
				select {
				case l.told <- name:
				default:
				}
				_, err = c.Write([]byte{taken})
				return err
			},
		}, slog.New(slog.DiscardHandler))
		if err != nil {
			return
		}
		l.mu.Lock()
		l.joined = b
		l.mu.Unlock()
	}()
	return pc, ctx.Err()
}

// versions answers as the daemon's discovery does.
func (l *linux) versions(c net.Conn, said *bufio.Reader, first string) error {
	for {
		line, err := said.ReadString('\n')
		if err != nil {
			return err
		}
		if line == "\r\n" {
			break
		}
	}
	status, body := "503 Service Unavailable", "{}"
	if l.serves.Load() && first == "GET /daemon/versions HTTP/1.1\r\n" {
		status, body = "200 OK", `{"versions":[{"version":"v1alpha1"}]}`
	}
	_, err := fmt.Fprintf(c, "HTTP/1.1 %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", status, len(body), body)
	return errors.Join(err, c.Close())
}

// takeKey answers as the initial RAM disk does, or as answer says.
func (l *linux) takeKey(c net.Conn) {
	defer func() { _ = c.Close() }()
	said := make([]byte, len("garam-logins 1\n")+64)
	if _, err := io.ReadFull(c, said); err != nil {
		return
	}
	key, ok := strings.CutPrefix(string(said), "garam-logins 1\n")
	assert.True(l.t, ok, "%q", said)
	l.mu.Lock()
	l.keys = append(l.keys, key)
	l.mu.Unlock()
	_, _ = io.WriteString(c, cmp.Or(l.answer, "opened\n"))
}

func (l *linux) TurnOff() error {
	l.saw("turn off")
	if l.deaf.Add(-1) < 0 && !l.hangs {
		l.ends()
	}
	return nil
}

func (l *linux) Stop() error {
	l.saw("stop")
	if l.lateBy > 0 {
		time.AfterFunc(l.lateBy, l.ends)
		return errors.New("it runs no more")
	}
	if l.unstoppable {
		return errors.New("it does not stop")
	}
	l.ends()
	return nil
}

func (l *linux) Done() <-chan struct{} { return l.done }

// hears waits until the Linux was told want, and forgets what came before.
func (l *linux) hears(want string) {
	l.t.Helper()
	limit := time.After(soon)
	for {
		select {
		case name := <-l.told:
			if name == want {
				return
			}
		case <-limit:
			require.Fail(l.t, "the Linux did not hear it", want)
		}
	}
}

// freezes is a Conn that reads nothing while frozen.
type freezes struct {
	net.Conn
	frozen *atomic.Bool
}

func (f *freezes) Read(p []byte) (int, error) {
	n, err := f.Conn.Read(p)
	for f.frozen.Load() {
		time.Sleep(time.Millisecond)
	}
	return n, err
}

func holds(t *testing.T) *Holder {
	t.Helper()
	dir, err := os.MkdirTemp("", "h")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	key, work := NewKey(), filepath.Join(t.TempDir(), "work.img")
	require.NoError(t, os.WriteFile(work, nil, 0o600))
	return &Holder{Folder: bridge.Folder(dir), Work: work, Key: &key, Log: slog.New(slog.DiscardHandler), Told: bridge.Told{
		Addresses: func(context.Context) ([]netip.Prefix, error) {
			return []netip.Prefix{netip.MustParsePrefix("192.0.2.4/24")}, nil
		},
		Memory: func(context.Context) (bridge.Memory, error) { return bridge.Memory{Total: 8, Available: 4}, nil },
	}}
}

// run runs h, and answers what ends it and what it came to.
func run(t *testing.T, h *Holder, m Machine) (end context.CancelFunc, over <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	came := make(chan error, 1)
	go func() { came <- h.Run(ctx, m) }()
	return cancel, came
}

func asks(h *Holder) (string, error) {
	c, err := net.Dial("unix", h.Folder.Daemon())
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(soon))
	if _, err := io.WriteString(c, "hello\n"); err != nil {
		return "", err
	}
	return bufio.NewReader(c).ReadString('\n')
}

func answers(t *testing.T, h *Holder) {
	t.Helper()
	require.Eventually(t, func() bool { said, err := asks(h); return err == nil && said == "the daemon heard hello\n" }, soon, 10*time.Millisecond)
}

func TestRun_GivesTheAppTheLinuxUntilItIsToldToEnd(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.refuses.Store(3)
	end, over := run(t, h, m)
	answers(t, h)
	assert.False(t, h.Folder.Off())
	told := map[string]bool{}
	for len(told) < 2 {
		select {
		case name := <-m.told:
			told[name] = true
		case <-time.After(soon):
			require.Fail(t, "the PC is not told", told)
		}
	}

	m.mu.Lock()
	first := m.joined
	m.mu.Unlock()
	require.NoError(t, first.Close())
	answers(t, h)

	end()
	require.NoError(t, <-over)
	assert.Equal(t, []string{"start", "turn off"}, m.seen())
	assert.True(t, h.Folder.Off())
	_, err := asks(h)
	assert.Error(t, err)
}

// The bridge is there for as long as the Linux ends in order: a login's
// renewal may still ask the PC for something.
func TestRun_KeepsTheBridgeWhileTheLinuxTurnsOff(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.hangs = true
	end, over := run(t, h, m)
	answers(t, h)
	end()
	require.Eventually(t, func() bool { return len(m.seen()) == 2 }, soon, time.Millisecond)
	answers(t, h)
	assert.False(t, h.Folder.Off())
	m.ends()
	require.NoError(t, <-over)
	assert.Equal(t, []string{"start", "turn off"}, m.seen())
	assert.True(t, h.Folder.Off())
}

func TestRun_StopsALinuxThatDoesNotTurnOff(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.hangs, h.offLimit = true, 50*time.Millisecond
	end, over := run(t, h, m)
	answers(t, h)
	end()
	require.NoError(t, <-over)
	assert.Equal(t, []string{"start", "turn off", "stop"}, m.seen())
	assert.True(t, h.Folder.Off())
}

// A Linux that has just started hears no power button yet.
func TestRun_PressesThePowerButtonUntilItIsHeard(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.deaf.Store(2)
	h.pressAgain = 10 * time.Millisecond
	end, over := run(t, h, m)
	answers(t, h)
	end()
	require.NoError(t, <-over)
	assert.Equal(t, []string{"start", "turn off", "turn off", "turn off"}, m.seen())
}

// macOS holds the console of a machine that is over for minutes.
func TestConsole_ClosesWhileMacOSHoldsIt(t *testing.T) {
	c, err := NewConsole()
	require.NoError(t, err)
	held, err := syscall.Dup(int(c.in.Fd()))
	require.NoError(t, err)
	defer func() { _ = syscall.Close(held) }()
	_, err = c.in.WriteString("the end")
	require.NoError(t, err)
	at := time.Now()
	require.NoError(t, c.Close())
	assert.Less(t, time.Since(at), 2*time.Second)
	assert.Equal(t, "the end", c.Last())
}

// Each of them has a login's renewal under way be done before what holds it
// ends it.
func TestOffLimit_IsLongerThanTheLinuxsOwn(t *testing.T) {
	limit := func(path string) time.Duration {
		t.Helper()
		unit, err := os.ReadFile(filepath.Join("..", "..", "..", path)) //nolint:gosec // the repository's own
		require.NoError(t, err)
		_, rest, ok := strings.Cut(string(unit), "\nTimeoutStopSec=")
		require.True(t, ok, path)
		value, _, _ := strings.Cut(rest, "\n")
		seconds, err := strconv.Atoi(value)
		require.NoError(t, err)
		return time.Duration(seconds) * time.Second
	}
	manager := limit("packaging/linux-system/files/both/etc/systemd/system/user@1000.service.d/zz-garam-stop.conf")
	for _, unit := range []string{"garam-bot-daemon.service", "garam-bot-runner@.service"} {
		assert.Greater(t, manager, limit("bot/packaging/"+unit), unit)
	}
	assert.Greater(t, OffLimit, manager)
}

// An app that took it for off would count a key as taken back.
func TestRun_SaysOffOfNoLinuxThatMayRun(t *testing.T) {
	t.Run("it does not stop", func(t *testing.T) {
		h, m := holds(t), newLinux(t)
		m.hangs, m.unstoppable, h.offLimit = true, true, 50*time.Millisecond
		end, over := run(t, h, m)
		answers(t, h)
		end()
		require.Error(t, <-over)
		assert.False(t, h.Folder.Off())
	})
	t.Run("it ended by itself as it was stopped", func(t *testing.T) {
		h, m := holds(t), newLinux(t)
		m.hangs, m.lateBy, h.offLimit = true, 50*time.Millisecond, 50*time.Millisecond
		end, over := run(t, h, m)
		answers(t, h)
		end()
		require.NoError(t, <-over)
		assert.True(t, h.Folder.Off())
	})
	t.Run("it was over before it was stopped", func(t *testing.T) {
		h, m := holds(t), newLinux(t)
		m.start, m.lateBy = errors.New("no"), 50*time.Millisecond
		_, over := run(t, h, m)
		require.ErrorIs(t, <-over, m.start)
		assert.True(t, h.Folder.Off(), "the next start would wait for it")
	})
	t.Run("it started halfway", func(t *testing.T) {
		h, m := holds(t), newLinux(t)
		m.start, m.unstoppable = errors.New("no"), true
		_, over := run(t, h, m)
		require.ErrorIs(t, <-over, m.start)
		assert.False(t, h.Folder.Off())
	})
	t.Run("another holder has one", func(t *testing.T) {
		h, m := holds(t), newLinux(t)
		off, err := h.Folder.Runs(t.Context(), h.Work)
		require.NoError(t, err)
		end, over := run(t, h, m)
		time.Sleep(50 * time.Millisecond)
		end()
		require.ErrorIs(t, <-over, context.Canceled)
		assert.Empty(t, m.seen())
		require.NoError(t, off())
	})
}

func TestRun_SaysThatTheLinuxEndedByItself(t *testing.T) {
	h, m := holds(t), newLinux(t)
	_, over := run(t, h, m)
	answers(t, h)
	m.ends()
	require.ErrorIs(t, <-over, ErrStopped)
	assert.Equal(t, []string{"start"}, m.seen())
	assert.True(t, h.Folder.Off())
	_, err := asks(h)
	assert.Error(t, err)
}

// What it held would hold on another network after the PC woke.
func TestRun_HasTheLinuxHoldNoAddressesWhileThePCSleeps(t *testing.T) {
	h, m := holds(t), newLinux(t)
	var will, woke func()
	stopped := false
	h.Sleeps = func(before, after func()) (func(), error) {
		will, woke = before, after
		return func() { stopped = true }, nil
	}
	quiet := func() {
		t.Helper()
		// What was on its way as the PC paused still comes.
		for settled := time.After(500 * time.Millisecond); ; {
			select {
			case line := <-m.told:
				require.NotEqual(t, bridge.PCAddresses, line, "a PC that sleeps tells its addresses")
				continue
			case <-settled:
			}
			break
		}
		select {
		case line := <-m.told:
			require.Fail(t, "a PC that sleeps tells of itself", line)
		case <-time.After(1500 * time.Millisecond):
		}
	}
	m.hangs = true
	m.refuses.Store(math.MaxInt32)
	end, over := run(t, h, m)
	require.Eventually(t, func() bool { return m.refuses.Load() < math.MaxInt32 }, soon, time.Millisecond)
	will() // before there is a bridge
	woke()
	m.refuses.Store(0)
	m.hears(bridge.PCAddresses)
	will()
	m.hears("no " + bridge.PCAddresses)
	quiet()

	// A bridge that is joined anew before the PC is asleep.
	m.mu.Lock()
	first := m.joined
	m.mu.Unlock()
	require.NoError(t, first.Close())
	m.hears("no " + bridge.PCAddresses)
	answers(t, h)
	quiet()
	woke()
	m.hears(bridge.PCAddresses)
	m.mu.Lock()
	second := m.joined
	m.mu.Unlock()
	require.NoError(t, second.Close())
	m.hears(bridge.PCAddresses)

	end()
	require.Eventually(t, func() bool { return len(m.seen()) == 2 }, soon, time.Millisecond)
	will() // while it ends in order
	m.hears("no " + bridge.PCAddresses)
	m.ends()
	require.NoError(t, <-over)
	assert.True(t, stopped)
}

// The PC sleeps on time also where the Linux reads nothing, and the Linux is
// told again once the PC woke.
func TestRun_HoldsTheSleepForNoLinuxThatReadsNothing(t *testing.T) {
	was := sleepLimit
	sleepLimit = 200 * time.Millisecond
	t.Cleanup(func() { sleepLimit = was })
	h, m := holds(t), newLinux(t)
	var will, woke func()
	h.Sleeps = func(before, after func()) (func(), error) {
		will, woke = before, after
		return func() {}, nil
	}
	end, over := run(t, h, m)
	answers(t, h)
	m.frozen.Store(true)
	at := time.Now()
	will()
	assert.Less(t, time.Since(at), 2*time.Second)
	at = time.Now()
	woke()
	assert.Less(t, time.Since(at), time.Second)
	for len(m.told) > 0 {
		<-m.told
	}
	m.frozen.Store(false)
	m.hears(bridge.PCAddresses)

	// A PC that woke before the bridge was paused.
	require.NoError(t, h.sleep.pause(t.Context(), h.sleep.b))
	m.hears("no " + bridge.PCAddresses)
	m.hears(bridge.PCAddresses)
	end()
	require.NoError(t, <-over)
}

// The Linux takes no address of the PC's while its clock is behind.
func TestRun_SetsTheClockOfTheLinuxBeforeItIsToldAgainAfterASleep(t *testing.T) {
	h, m := holds(t), newLinux(t)
	var will, woke func()
	h.Sleeps = func(before, after func()) (func(), error) {
		will, woke = before, after
		return func() {}, nil
	}
	set := 0
	h.wakes = func(context.Context) error {
		set++
		for settled := time.After(1500 * time.Millisecond); ; {
			select {
			case line := <-m.told:
				assert.NotEqual(t, bridge.PCAddresses, line, "it is told before its clock is set")
			case <-settled:
				return errors.New("no")
			}
		}
	}
	end, over := run(t, h, m)
	answers(t, h)
	m.hears(bridge.PCAddresses)
	will()
	m.hears("no " + bridge.PCAddresses)

	woke()

	assert.Equal(t, 1, set)
	// Also where the clock could not be set.
	m.hears(bridge.PCAddresses)
	end()
	require.NoError(t, <-over)
}

func TestRun_StartsNoLinuxWhereItIsNotToldOfThePCsSleep(t *testing.T) {
	h, m := holds(t), newLinux(t)
	no := errors.New("no")
	h.Sleeps = func(func(), func()) (func(), error) { return nil, no }
	_, over := run(t, h, m)
	require.ErrorIs(t, <-over, no)
	assert.Empty(t, m.seen())
	assert.True(t, h.Folder.Off())
}

func TestRun_GivesTheKeyOnceAndGoesOnWithNoDiskThatIsNotOpen(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.refuses.Store(2)
	end, over := run(t, h, m)
	answers(t, h)
	end()
	require.NoError(t, <-over)
	assert.Equal(t, []string{string(h.Key.Bytes())}, m.keys)

	for answer, want := range map[string]string{
		"unreadable\n": ErrLogins.Error(),
		"failed\n":     "the key may fit it",
		"something\n":  "answers",
	} {
		h, m := holds(t), newLinux(t)
		m.answer = answer
		_, over := run(t, h, m)
		err := <-over
		require.ErrorContains(t, err, want)
		assert.Equal(t, answer == "unreadable\n", errors.Is(err, ErrLogins))
		assert.NotContains(t, err.Error(), string(h.Key.Bytes()[:8]))
		assert.Equal(t, []string{"start", "stop"}, m.seen())
		assert.Len(t, m.keys, 1)
		assert.True(t, h.Folder.Off())
	}
}

func TestRun_GivesNoKeyToALinuxThatIsOver(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.refuses.Store(math.MaxInt32)
	_, over := run(t, h, m)
	require.Eventually(t, func() bool { return len(m.seen()) == 1 }, soon, time.Millisecond)
	m.ends()
	require.ErrorIs(t, <-over, ErrStopped)
	assert.True(t, h.Folder.Off())

	h, m = holds(t), newLinux(t)
	m.refuses.Store(math.MaxInt32)
	end, over := run(t, h, m)
	require.Eventually(t, func() bool { return len(m.seen()) == 1 }, soon, time.Millisecond)
	end()
	require.ErrorIs(t, <-over, context.Canceled)
	assert.Equal(t, []string{"start", "stop"}, m.seen())
}

func TestKey_IsPrintedByNothing(t *testing.T) {
	k := NewKey()
	assert.NotEqual(t, k.Bytes(), NewKey().Bytes())
	again, err := KeyOf(k.Bytes())
	require.NoError(t, err)
	assert.Equal(t, k.Bytes(), again.Bytes())
	_, err = KeyOf(k.Bytes()[:63])
	require.Error(t, err)
	for _, how := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q", "%d"} {
		assert.Equal(t, "a key", fmt.Sprintf(how, k), how)
		assert.Regexp(t, `\{(K:)?a key\}$`, fmt.Sprintf(how, struct{ K Key }{k}), how)
	}
	// A field that is not exported, by every way that a byte of the key could
	// be written.
	in := struct{ k Key }{k}
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("in", "value", in, "at", &in, "key", k)
	slog.New(slog.NewJSONHandler(&log, nil)).Info("in", "value", in, "at", &in, "key", k)
	said := log.String()
	for _, how := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q", "%d"} {
		said += fmt.Sprintf(how+how, in, &in)
	}
	for _, how := range []string{"%d", "%#v", "%x", "%X", "%s", "%q"} {
		some := strings.Trim(fmt.Sprintf(how, k.Bytes()[:8]), "[]{}\"")
		assert.NotContains(t, said, strings.TrimPrefix(some, "byte{"), how)
	}
	inJSON, err := json.Marshal(map[string]any{"key": k, "in": &k})
	require.NoError(t, err)
	assert.JSONEq(t, `{"key":"a key","in":"a key"}`, string(inJSON))
}

func TestRun_LeavesTheLinuxOffWhereItDoesNotStart(t *testing.T) {
	h, m := holds(t), newLinux(t)
	m.start = errors.New("no")
	_, over := run(t, h, m)
	require.ErrorIs(t, <-over, m.start)
	assert.Equal(t, []string{"start", "stop"}, m.seen())
	assert.True(t, h.Folder.Off())
}

// The logins of a holder that was made without a key would lie in the
// open.
func TestRun_StartsNothingWithoutAKeyButWhereThePCHasNoDiskOfLogins(t *testing.T) {
	h, m := holds(t), newLinux(t)
	h.Key = nil
	_, over := run(t, h, m)
	require.ErrorIs(t, <-over, ErrNotStarted)
	assert.Empty(t, m.seen(), "no machine was started")

	h, m = holds(t), newLinux(t)
	h.Key, h.keyless = nil, true
	m.noDisk = true
	end, over := run(t, h, m)
	answers(t, h)
	end()
	require.NoError(t, <-over)
	assert.Empty(t, m.keys)
}
