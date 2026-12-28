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

// Mark returns a new entry for the environment of an engine's process.
func Mark() string { return variable + "=" + rand.Text() }

// End kills every process whose environment holds mark, except keep and what descends from it; a
// keep of 0 excepts none.
func End(mark string, keep int) {
	// A process may start another while the list is read, so it is read until it names none.
	for range 10 {
		found := false
		environs, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, path := range environs {
			raw, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(append([]byte{0}, raw...), []byte("\x00"+mark+"\x00")) {
				continue
			}
			pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path)))
			if err != nil || descends(pid, keep) {
				continue
			}
			found = true
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if !found {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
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
