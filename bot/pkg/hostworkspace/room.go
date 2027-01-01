package hostworkspace

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The wait for room of garam ADR-0469 decision 8. A runner asks over a
// connection it keeps while its command runs:
//
//	runner  "usual <bytes> <from>"  or  "big <bytes> <from>"
//	daemon  "say <words>"           at most once, what it waits for
//	daemon  "go"  or  "no <words>"
//	runner  "at <group>"            the group the command was moved into
//
// <from> is the command group the asker is in already, "-" for none.
const (
	roomUsual = "usual"
	roomBig   = "big"
	roomGo    = "go"
	roomNo    = "no "
	roomSay   = "say "
	roomAt    = "at "
	roomNone  = "-"
)

const (
	// usualStart is what a usual command counts as while just started, and
	// what is needed free for one to start.
	usualStart = gib / 2
	// startCounts is how long a usual command just started counts so.
	startCounts = 10 * time.Second
	// bigCounts is how long a big command counts at its limit, since a
	// build grows late.
	bigCounts = 5 * time.Minute
	// usualWaits is how long a usual command waits, short enough that the
	// engine's own time limit does not end it, and bigWaits a big one.
	usualWaits = time.Minute
	bigWaits   = 30 * time.Minute
	// roomLook is how often a waiting command is looked at again.
	roomLook = 500 * time.Millisecond
	// maxAsking bounds the connections served at once.
	maxAsking = 1024
)

// RoomReadings are what the wait for room reads of the PC.
type RoomReadings struct {
	// Used is what all Bots together use now, and Available what the PC
	// can still give out. One that cannot be read admits every command.
	Used, Available func() (uint64, error)
	// Refuses is why no command starts at all, and empty where one may. nil
	// refuses none.
	Refuses func() string
}

// Room is the daemon's decision of when a command of the engine's shell
// tool starts: it admits one that fits beside what the Bots use and what
// the commands just started have yet to take.
type Room struct {
	limits func() Limits
	read   RoomReadings
	log    *slog.Logger

	usualWaits, bigWaits, look time.Duration
	now                        func() time.Time

	mu sync.Mutex
	// running are the commands admitted and not over, and queue the big
	// ones that wait, the first first.
	running map[*asking]struct{}
	queue   []*asking
}

// asking is one command that waits or runs.
type asking struct {
	big   bool
	bytes uint64
	// from is the command group it asks from, and group the one it runs in.
	from, group string
	since       time.Time
}

// NewRoom is the wait for room of a PC held to what limits answers,
// which is asked at each look.
func NewRoom(limits func() Limits, read RoomReadings, log *slog.Logger) *Room {
	return &Room{
		limits: limits, read: read, log: log,
		usualWaits: usualWaits, bigWaits: bigWaits, look: roomLook, now: time.Now,
		running: map[*asking]struct{}{},
	}
}

// answer serves one command: it admits or refuses it, and counts it until
// its connection ends.
func (r *Room) answer(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	lines := bufio.NewReader(io.LimitReader(conn, 64<<10))
	first, err := lines.ReadString('\n')
	if err != nil {
		return
	}
	fields := strings.Fields(first)
	if len(fields) != 3 || (fields[0] != roomUsual && fields[0] != roomBig) {
		return
	}
	bytes, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return
	}
	a := &asking{big: fields[0] == roomBig, bytes: bytes}
	if fields[2] != roomNone {
		a.from = fields[2]
	}
	// What the runner sends next, and that it went, are read apart from
	// the wait, which its going ends.
	group := make(chan string, 1)
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		defer cancel()
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				return
			}
			if at, ok := strings.CutPrefix(strings.TrimSpace(line), roomAt); ok {
				select {
				case group <- at:
				default:
				}
			}
		}
	}()

	say := func(words string) { _, _ = io.WriteString(conn, words+"\n") }
	why, ok := r.admit(ctx, a, func(why string) { say(roomSay + why) })
	if ctx.Err() != nil {
		return
	}
	if !ok {
		say(roomNo + why)
		return
	}
	defer r.over(a)
	say(roomGo)
	select {
	case at := <-group:
		r.mu.Lock()
		a.group = at
		r.mu.Unlock()
	case <-gone:
		return
	}
	<-gone
}

// admit waits until a fits, no longer than its kind waits. It says once
// what it waits for, where it waits, and answers why it did not fit.
func (r *Room) admit(ctx context.Context, a *asking, wait func(string)) (string, bool) {
	waits := r.usualWaits
	if a.big {
		waits = r.bigWaits
		r.mu.Lock()
		r.queue = append(r.queue, a)
		r.mu.Unlock()
		defer r.leave(a)
	}
	ticker := time.NewTicker(r.look)
	defer ticker.Stop()
	timeout := time.NewTimer(waits)
	defer timeout.Stop()
	said := false
	for {
		// Waiting makes no room of this kind.
		if r.read.Refuses != nil {
			if why := r.read.Refuses(); why != "" {
				return why + "; it was not run", false
			}
		}
		why, ok := r.try(a)
		if ok {
			return "", true
		}
		if !said && a.big {
			wait(why + "; run it in the background, as it may wait up to " + waits.String())
			said = true
		}
		select {
		case <-ctx.Done():
			return "", false
		case <-timeout.C:
			return why + "; it was not run, try again later", false
		case <-ticker.C:
		}
	}
}

func (r *Room) leave(a *asking) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue = slices.DeleteFunc(r.queue, func(q *asking) bool { return q == a })
}

func (r *Room) over(a *asking) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, a)
}

// try admits a where it fits now.
func (r *Room) try(a *asking) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	need := usualStart
	if a.big {
		need = a.bytes
		if len(r.queue) > 0 && r.queue[0] != a {
			return "a big command waits for those asked before it", false
		}
	}
	if why, ok := r.fits(need); !ok && r.runs() > 0 {
		return why, false
	}
	a.since = r.now()
	r.running[a] = struct{}{}
	if a.big {
		r.queue = slices.DeleteFunc(r.queue, func(q *asking) bool { return q == a })
	}

	return "", true
}

// runs counts the commands that run. One that waits for a big command it
// asked for itself runs nothing meanwhile. r.mu is held.
func (r *Room) runs() int {
	waiting := map[string]bool{}
	for _, q := range r.queue {
		if q.from != "" {
			waiting[q.from] = true
		}
	}
	n := 0
	for a := range r.running {
		if a.group == "" || !waiting[a.group] {
			n++
		}
	}

	return n
}

// fits reports whether need more stays within the limit of all Bots and
// leaves the PC its reserve, with what the commands just started have yet
// to take counted. r.mu is held.
func (r *Room) fits(need uint64) (string, bool) {
	used, err := r.read.Used()
	if err != nil {
		return "", true
	}
	available, err := r.read.Available()
	if err != nil {
		return "", true
	}
	limits := r.limits()
	var coming uint64
	for a := range r.running {
		coming += r.coming(a)
	}
	free := uint64(0)
	if taken := used + coming; taken < limits.All {
		free = limits.All - taken
	}
	pc := uint64(0)
	if held := coming + limits.Reserve; held < available {
		pc = available - held
	}
	// The PC keeps more than its reserve; the Bots may use all of theirs.
	if need <= free && need < pc {
		return "", true
	}

	return "waiting for memory: the command needs " + amount(need) + " and " + amount(min(free, pc)) + " are free for bots", false
}

// coming is what a has yet to take of what it counts as. r.mu is held.
func (r *Room) coming(a *asking) uint64 {
	age := r.now().Sub(a.since)
	if !a.big {
		if age < startCounts {
			return usualStart
		}
		return 0
	}
	if age >= bigCounts {
		return 0
	}
	// What it holds already is in what the Bots use.
	if a.group != "" {
		if held, err := memoryCurrent(a.group); err == nil {
			return a.bytes - min(held, a.bytes)
		}
	}

	return a.bytes
}

// memoryCurrent is what the group at dir uses.
func memoryCurrent(dir string) (uint64, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "memory.current")) //nolint:gosec // the kernel's file of a group
	if err != nil {
		return 0, err
	}

	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}
