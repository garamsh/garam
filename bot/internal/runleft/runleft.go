// Package runleft ends the processes a run of an engine left behind.
//
// An engine starts a command in a session of its own, and what a command puts in the background
// leaves the engine's process group and its parent, so a run's processes are told by an entry of
// their environment, which each inherits. They are found where the system has a /proc.
package runleft

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// variable names the entry. Its value is no secret and names nothing.
const variable = "GARAM_BOT_RUN"

// settleLimit bounds the wait for processes that are starting a program.
const settleLimit = 2 * time.Second

// Mark returns a new entry for the environment of an engine's process.
func Mark() string { return variable + "=" + rand.Text() }

// End kills every process whose environment holds mark, except keep and what descends from it; a
// keep of 0 excepts none.
//
// A process that is starting a program has no environment to read until it has, and one may start
// another and end after the list was read. So End returns only once two readings in a row named
// none and met no such start, or after settleLimit.
func End(mark string, keep int) {
	quiet := 0
	for deadline := time.Now().Add(settleLimit); quiet < 2 && time.Now().Before(deadline); {
		again := false
		environs, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, path := range environs {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path)))
			if err != nil {
				continue
			}
			marked := bytes.Contains(append([]byte{0}, raw...), []byte("\x00"+mark+"\x00"))
			if !marked && (len(raw) > 0 || !starting(pid)) || descends(pid, keep) {
				continue
			}
			again = true
			if marked {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		if again {
			quiet = 0
		} else {
			quiet++
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The flags of /proc/<pid>/stat for a process that is ending and for a thread of the kernel.
const (
	flagExiting = 0x00000004
	flagKernel  = 0x00200000
)

// starting is whether pid, whose environment read as empty, is a process whose environment is yet
// to be there: the kernel names where it ends once the program is in place, and it may have since
// the read.
func starting(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	// The fields follow the name, which is in parentheses, from the third on.
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 49 || fields[0] == "Z" || fields[0] == "X" {
		return false
	}
	flags, err := strconv.ParseUint(fields[6], 10, 64)
	if err != nil || flags&(flagExiting|flagKernel) != 0 {
		return false
	}
	start, end := fields[47], fields[48]

	return end == "0" || end != start
}

// descends is whether pid is of, or a process of started it, directly or through others.
func descends(pid, of int) bool {
	for of > 1 && pid > 1 {
		if pid == of {
			return true
		}
		stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			return false
		}
		// The parent is the second field after the name, which alone may hold spaces.
		fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if len(fields) < 2 {
			return false
		}
		pid, _ = strconv.Atoi(fields[1])
	}

	return false
}
