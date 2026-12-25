package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// System is what the launcher asks of the PC it runs on.
type System interface {
	// Boot is an identity of the PC's current start.
	Boot() string
	// Session is the person's sign-in the launcher runs in, "" where it
	// runs in none.
	Session() string
	// Self is the launcher's own process, which the program goes on in.
	Self() (Process, error)
	// Alive says whether a process still runs.
	Alive(Process) bool
}

// Process names a process so that no later one is taken for it.
type Process struct {
	PID   int    `json:"pid"`
	Start string `json:"start"`
	Boot  string `json:"boot"`
}

// running is a start whose program was not seen to end. A file per
// process says so in place of a lock the program would inherit: an open
// descriptor of the launcher's would reach a bot's sandbox.
type running struct {
	Process
	// Part is "" for a workspace's runner.
	Part    Part   `json:"part"`
	Version string `json:"version"`
}

func (l *Launcher) runningDir() string { return filepath.Join(l.places.State, "running") }

// register writes down that this process becomes a program of version.
func (l *Launcher) register(part Part, version string) error {
	self, err := l.system.Self()
	if err != nil {
		return fmt.Errorf("read the launcher's own process: %w", err)
	}
	raw, err := json.Marshal(running{self, part, version})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.runningDir(), dirMode); err != nil {
		return err
	}
	return replace(filepath.Join(l.runningDir(), strconv.Itoa(self.PID)), raw)
}

// allRunning reads what runs, and forgets what ended.
func (l *Launcher) allRunning() []running {
	entries, _ := os.ReadDir(l.runningDir())
	var all []running
	for _, e := range entries {
		path := filepath.Join(l.runningDir(), e.Name())
		raw, err := os.ReadFile(path) //nolint:gosec // the launcher's own folder
		var r running
		if errors.Join(err, json.Unmarshal(raw, &r)) != nil || !l.system.Alive(r.Process) {
			_ = os.Remove(path)
			continue
		}
		all = append(all, r)
	}
	return all
}

func (l *Launcher) running(part Part) []running {
	self, _ := l.system.Self()
	return slices.DeleteFunc(l.allRunning(), func(r running) bool { return r.Part != part || r.Process == self })
}

// Linux is the PC as /proc tells it.
type Linux struct{}

// Boot implements System.
func (Linux) Boot() string {
	raw, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(raw))
}

// Session implements System.
func (Linux) Session() string { return os.Getenv("XDG_SESSION_ID") }

// Self implements System.
func (s Linux) Self() (Process, error) {
	pid := os.Getpid()
	_, start, err := stat(pid)
	return Process{PID: pid, Start: start, Boot: s.Boot()}, err
}

// Alive implements System.
func (s Linux) Alive(p Process) bool {
	state, start, err := stat(p.PID)
	return err == nil && start == p.Start && s.Boot() == p.Boot && state != "Z" && state != "X"
}

// stat reads a process's state and when it started, which an exec keeps
// (proc_pid_stat(5)).
func stat(pid int) (state, start string, err error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", "", err
	}
	// The name in brackets may hold spaces and brackets.
	_, rest, _ := strings.Cut(string(raw[strings.LastIndexByte(string(raw), ')')+1:]), " ")
	fields := strings.Fields(rest)
	const startAt = 22 - 3
	if len(fields) <= startAt {
		return "", "", fmt.Errorf("/proc/%d/stat is of another form", pid)
	}
	return fields[0], fields[startAt], nil
}
