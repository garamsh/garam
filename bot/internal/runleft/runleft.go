// Package runleft ends the processes a run of an engine left behind.
//
// An engine starts a command in a session of its own, and what a command puts in the background
// leaves the engine's process group and its parent. Two things tell a run's processes all the same:
// an entry of their environment, which each inherits, and, where this process has asked to be the
// parent of what its own processes detach (Adopt), that they descend from it. They are found where
// the system has a /proc.
package runleft

import (
	"bytes"
	"crypto/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// variable names the entry. Its value is no secret and names nothing.
const variable = "GARAM_BOT_RUN"

// settleLimit bounds one End.
const settleLimit = 2 * time.Second

// adopts is set once Adopt has made this process the parent of what its processes detach.
var adopts atomic.Bool

// marks holds each entry Mark drew until an End that kept nothing found nothing left of its run.
var marks sync.Map

// Mark returns a new entry for the environment of an engine's process.
func Mark() string {
	mark := variable + "=" + rand.Text()
	marks.Store(mark, nil)

	return mark
}

// Adopt has every process that this one's descendants detach become its child, so that End finds one
// that cleared its environment too. From then on End takes a descendant of this process for one a
// run left unless it has the entry of a run that goes on, so a program calls it that starts no other
// while it calls End. It does nothing where the system has no such thing.
func Adopt() error {
	taken, err := adopt()
	adopts.Store(taken)

	return err
}

// End kills every process of the run of mark, except keep and what descends from it, and reports
// whether none is left. A keep of 0 excepts none. A process with the entry of another run that goes
// on is not touched; one with an entry Mark did not draw wrote it itself.
//
// A process that is starting a program has no environment to read until it has, and one may start
// another and end after the list was read. So End returns only once two readings in a row named
// none and met no such start, or after settleLimit.
func End(mark string, keep int) bool {
	left := false
	quiet := 0
	for deadline := time.Now().Add(settleLimit); quiet < 2 && time.Now().Before(deadline); {
		var again bool
		if left, again = endOnce(mark, keep); again {
			quiet = 0
		} else {
			quiet++
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !left && keep == 0 {
		marks.Delete(mark)
	}

	return !left
}

// endOnce kills what one reading of the processes shows of the run. left is whether it showed any,
// and again whether another reading may show more.
func endOnce(mark string, keep int) (left, again bool) {
	self, adopting := os.Getpid(), adopts.Load()
	all := readProcesses()
	if _, seen := all[self]; adopting && !seen {
		return true, true
	}
	for pid, p := range all {
		// Every process of the run descends from one that adopts, so no other's environment is read.
		if pid == self || p.ended() || adopting && !all.descends(pid, self) || all.descends(pid, keep) {
			continue
		}
		raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
		entry := entryOf(raw)
		switch {
		case err == nil && len(raw) == 0 && p.starting():
			left, again = left || adopting, true
		case entry == mark || adopting && !goesOn(entry):
			left, again = true, true
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}

	return left, again
}

// Reap waits for the processes that Adopt made this one's children and that have ended, except keep.
// A program calls it while it waits for no other process it started itself.
func Reap(keep int) {
	if !adopts.Load() {
		return
	}
	self := os.Getpid()
	for pid, p := range readProcesses() {
		if p.parent == self && pid != keep && p.ended() {
			_, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
		}
	}
}

// goesOn is whether entry is of a run that has not ended.
func goesOn(entry string) bool {
	_, held := marks.Load(entry)

	return held
}

// entryOf is the entry of variable in environ, empty where it holds none.
func entryOf(environ []byte) string {
	for entry := range bytes.SplitSeq(environ, []byte{0}) {
		if bytes.HasPrefix(entry, []byte(variable+"=")) {
			return string(entry)
		}
	}

	return ""
}

// process is what /proc/<pid>/stat says of a process.
type process struct {
	parent int
	state  string
	flags  uint64
	// envStart and envEnd are where its environment lies, 0 until its program is in place.
	envStart, envEnd string
}

// The flags of /proc/<pid>/stat for a process that is ending and for a thread of the kernel.
const (
	flagExiting = 0x00000004
	flagKernel  = 0x00200000
)

// ended is whether nothing of the process runs any more.
func (p process) ended() bool { return p.state == "Z" || p.state == "X" }

// starting is whether the process, whose environment read as empty, is one whose environment is yet
// to be there: the kernel names where it ends once the program is in place, and it may have since
// the read.
func (p process) starting() bool {
	return p.flags&(flagExiting|flagKernel) == 0 && (p.envEnd == "0" || p.envEnd != p.envStart)
}

// processes are the system's by their identifiers.
type processes map[int]process

func readProcesses() processes {
	all := processes{}
	proc, err := os.Open("/proc")
	if err != nil {
		return all
	}
	defer func() { _ = proc.Close() }()
	names, _ := proc.Readdirnames(-1)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + name + "/stat")
		if err != nil {
			continue
		}
		// The fields follow the name, which is in parentheses and may hold spaces, from the third on.
		fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if len(fields) < 49 {
			continue
		}
		p := process{state: fields[0], envStart: fields[47], envEnd: fields[48]}
		p.parent, _ = strconv.Atoi(fields[1])
		p.flags, _ = strconv.ParseUint(fields[6], 10, 64)
		all[pid] = p
	}

	return all
}

// descends is whether pid is of, or a process of started it, directly or through others.
func (all processes) descends(pid, of int) bool {
	// A reading is not of one moment, so a chain in it may close on itself.
	for range len(all) {
		if of < 1 || pid < 1 {
			return false
		}
		if pid == of {
			return true
		}
		pid = all[pid].parent
	}

	return false
}
