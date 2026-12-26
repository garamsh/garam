package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// System is what the launcher asks of the PC it runs on.
type System interface {
	// Boot is an identity of the PC's current start.
	Boot() string
	// Session is the person's sign-in at the PC's screen, "" where none is
	// known.
	Session() string
	// Self is the launcher's own process, which the program goes on in.
	Self() (Process, error)
	// Alive says whether a process still runs.
	Alive(Process) bool
	// Gone answers those of the uids that are no account's any more. One
	// it cannot tell of is none of them.
	Gone(uids []int) map[int]bool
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

// allRunning reads what runs.
func (l *Launcher) allRunning() []running {
	entries, _ := os.ReadDir(l.runningDir())
	var all []running
	for _, e := range entries {
		if r := l.reads(e.Name()); r != nil {
			all = append(all, *r)
		}
	}
	return all
}

// reads answers the process a file of the folder names, nil where it
// runs no more.
func (l *Launcher) reads(name string) *running {
	raw, err := os.ReadFile(filepath.Join(l.runningDir(), name))
	var r running
	if errors.Join(err, json.Unmarshal(raw, &r)) != nil || !l.system.Alive(r.Process) {
		return nil
	}
	return &r
}

// running are the others that run of part, but for the app that this
// start takes over from.
func (l *Launcher) running(part Part) []running {
	self, _ := l.system.Self()
	return slices.DeleteFunc(l.allRunning(), func(r running) bool {
		return r.Part != part || r.Process == self || part == App && r.PID == l.follows.from
	})
}

// Linux is the PC as /proc tells it.
type Linux struct{}

// Boot implements System.
func (Linux) Boot() string {
	raw, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(raw))
}

// Session implements System. It is logind that knows it: GNOME starts an
// app in a unit of the user manager, which is in no session, and gives it
// no XDG_SESSION_ID.
func (Linux) Session() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "loginctl", "show-user", strconv.Itoa(os.Getuid()), "--property=Display", "--value").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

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

// Gone implements System. getent asks every source of accounts the PC
// has, and not /etc/passwd alone. It exits with 2 where one of the uids
// is in none (getent(1)).
func (Linux) Gone(uids []int) map[int]bool {
	if len(uids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := []string{"passwd"}
	for _, uid := range uids {
		args = append(args, strconv.Itoa(uid))
	}
	out, err := exec.CommandContext(ctx, "getent", args...).Output() //nolint:gosec // numbers
	const notFound = 2
	if exit := (*exec.ExitError)(nil); !errors.As(err, &exit) || exit.ExitCode() != notFound {
		if err != nil {
			fmt.Fprintf(os.Stderr, "garam-launch: whose accounts are left is not known: %v\n", err)
		}
		return nil
	}
	gone := map[int]bool{}
	for _, uid := range uids {
		gone[uid] = true
	}
	for line := range strings.Lines(string(out)) {
		if fields := strings.Split(line, ":"); len(fields) > 2 {
			if uid, err := strconv.Atoi(fields[2]); err == nil {
				delete(gone, uid)
			}
		}
	}
	return gone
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
