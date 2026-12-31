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
	"errors"
	"fmt"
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

// maxNamed bounds how many processes End names.
const maxNamed = 5

// adopts is set once Adopt has made this process the parent of what its processes detach.
var adopts atomic.Bool

// marks holds each entry Mark drew until an End that kept nothing.
var marks sync.Map

// Mark returns a new entry for the environment of an engine's process.
func Mark() string {
	mark := variable + "=" + rand.Text()
	marks.Store(mark, nil)

	return mark
}

// Adopt has every process that this one's descendants detach become its child, so that End finds one
// that cleared its environment too, and keeps this one's memory from them, though they are of its user.
// From then on End takes a descendant of this process for one a run left unless it has the entry of a
// run that goes on, so a program calls it that starts no other while it calls End. It does nothing where
// the system has no such thing.
func Adopt() error {
	taken, err := adopt()
	adopts.Store(taken)

	return err
}

// Sees is whether End can know what is left of a run: this process adopts, and the system lists it.
func Sees() bool {
	_, found := readProcesses()[os.Getpid()]

	return adopts.Load() && found
}

// ownVariable is the place's, which spells it for itself: 1 where the sandbox's processes are its own
// and end with the program it was made for.
const ownVariable = "GARAM_BOT_OWN_PROCESSES"

// EndAll returns what ends this process and with it every other of its sandbox, which the kernel does
// where it is the first of a container or the place says so. It is nil where others would run on, as on
// a computer whose processes are not the bot's alone.
func EndAll() func() {
	if os.Getpid() != 1 && os.Getenv(ownVariable) != "1" {
		return nil
	}

	return func() { os.Exit(1) }
}

// End kills every process of the run of mark, except keep and what descends from it, and answers an
// error that names what is left, nil where nothing is. A keep of 0 excepts none, and ends the run: what
// is left of it then is any later End's to kill. A process with the entry of another run that goes on is
// not touched; one with an entry Mark did not draw wrote it itself.
//
// A process that is starting a program has no environment to read until it has, and one may start
// another and end after the list was read. So End says that nothing is left only once two readings in a
// row named none, met no such start and showed no process that the reading before did not, one that has
// ended included: what starts the next and ends stays to be seen until Reap. It gives up after
// settleLimit.
func End(mark string, keep int) error { return end(mark, keep, settleLimit) }

// end is End within limit.
func end(mark string, keep int, limit time.Duration) error {
	if keep == 0 {
		marks.Delete(mark)
	}
	var left []string
	seen := processes{}
	quiet := 0
	for deadline := time.Now().Add(limit); quiet < 2 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		all, named, again := endOnce(mark, keep, seen)
		seen, left = all, named
		if again {
			quiet = 0
		} else {
			quiet++
		}
	}
	switch {
	case quiet >= 2:
		return nil
	case len(left) == 0:
		return errors.New("processes start others faster than they can be listed")
	}

	return fmt.Errorf("these run on: %s", strings.Join(left, ", "))
}

// endOnce kills what one reading of the processes shows of the run. left names the first of them, and
// again is whether another reading may show more, as it may where this one shows a process that seen,
// the reading before, did not.
func endOnce(mark string, keep int, seen processes) (all processes, left []string, again bool) {
	self, adopting := os.Getpid(), adopts.Load()
	all = readProcesses()
	if _, found := all[self]; adopting && !found {
		return all, []string{"what the list of processes does not show"}, true
	}
	for pid, p := range all {
		// Every process of the run descends from one that adopts, so no other's environment is read.
		if pid == self || adopting && !all.descends(pid, self) || all.descends(pid, keep) {
			continue
		}
		if p.ended() {
			if _, before := seen[pid]; adopting && !before {
				again = true
			}
			continue
		}
		raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
		entry := entryOf(raw)
		switch {
		case err == nil && len(raw) == 0 && p.starting():
			again = true
		case entry == mark || adopting && !goesOn(entry):
			again = true
			_ = syscall.Kill(pid, syscall.SIGKILL)
		default:
			continue
		}
		if len(left) < maxNamed {
			left = append(left, strconv.Itoa(pid)+" "+p.name)
		}
	}

	return all, left, again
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
	name   string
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
		_, named, _ := bytes.Cut(stat[:max(bytes.LastIndexByte(stat, ')'), 0)], []byte("("))
		fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if len(fields) < 49 {
			continue
		}
		p := process{name: string(named), state: fields[0], envStart: fields[47], envEnd: fields[48]}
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
