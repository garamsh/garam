package hostworkspace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// The groups a runner makes in its own control group (garam ADR-0469
// decision 1), each below the unit's.
const (
	conversationGroup = "conversation"
	commandGroup      = "command-"
	// restGroup holds the commands past maxCommandGroups together.
	restGroup = "command-rest"
)

const (
	cgroupRoot = "/sys/fs/cgroup"
	// maxCommandGroups bounds how many commands have a group of their own
	// at once, so that a sandbox cannot fill the PC with groups.
	maxCommandGroups = 64
	// moveAnswer is how long the answer to a moved process may take.
	moveAnswer = 5 * time.Second
	cpuPeriod  = 100000
)

// groups are a runner's control groups, and the socket a command of its
// sandbox asks to be moved through. The socket does that alone: it reads
// nothing, so a caller chooses neither the group nor its limit.
type groups struct {
	log    *slog.Logger
	limits runnerGroups
	// dir is the unit's group as a path of the file system, and
	// conversation the conversation's as /proc names it.
	dir, conversation string
	// made counts the command groups made so far, for their names.
	made     int
	listener net.Listener
}

// startGroups makes the conversation's group, puts this process in it, so
// that what it starts is in it, and serves the moves of commands at
// socketDir. Where the groups cannot be made, the socket still answers
// and moves nothing: the unit's own limit holds all of it.
func startGroups(limits runnerGroups, socketDir string, log *slog.Logger) (*groups, error) {
	g := &groups{log: log, limits: limits}
	listener, err := net.Listen("unix", filepath.Join(socketDir, moveSocketName))
	if err != nil {
		return nil, fmt.Errorf("the socket of commands' groups: %w", err)
	}
	g.listener = ownAccount{Listener: listener, log: log}
	if err := g.make(); err != nil {
		log.Warn("the commands' groups cannot be made; the unit's limit holds them all", "error", err)
		g.conversation = ""
	}
	go g.serve()

	return g, nil
}

// make makes the conversation's group in this process's own, which has to
// hold this process alone, as a unit's that just started does: one that
// holds more is not this runner's to divide.
func (g *groups) make() error {
	self := os.Getpid()
	own, err := groupOf(self)
	if err != nil {
		return err
	}
	g.dir = filepath.Join(cgroupRoot, own)
	procs, err := os.ReadFile(filepath.Join(g.dir, "cgroup.procs"))
	if err != nil {
		return err
	}
	if held := strings.Fields(string(procs)); len(held) != 1 || held[0] != strconv.Itoa(self) {
		return errors.New("the runner is not alone in its control group")
	}
	conversation := filepath.Join(g.dir, conversationGroup)
	if err := os.Mkdir(conversation, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if err := writeGroup(conversation, "cgroup.procs", strconv.Itoa(self)); err != nil {
		return err
	}
	g.conversation = filepath.Join(own, conversationGroup)
	if err := writeGroup(g.dir, "cgroup.subtree_control", "+memory"); err != nil {
		return err
	}
	// Without the cpu controller the memory limits hold all the same
	// (decision 14).
	if err := writeGroup(g.dir, "cgroup.subtree_control", "+cpu"); err != nil {
		g.log.Info("commands have no CPU limit of their own", "error", err)
	}

	return writeGroup(conversation, "memory.max", strconv.FormatUint(g.limits.Conversation, 10))
}

func (g *groups) serve() {
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			return
		}
		// One at a time, so that two commands never take one group and a
		// sandbox that connects in a flood queues behind itself.
		g.answer(conn)
	}
}

// answer moves the process that connected and then tells it to go on.
func (g *groups) answer(conn net.Conn) {
	defer conn.Close()
	pid, err := peerPID(conn)
	if err == nil {
		err = g.move(pid)
	}
	if err != nil {
		g.log.Warn("a command is not moved to a group of its own", "error", err)
	}
	_ = conn.SetWriteDeadline(time.Now().Add(moveAnswer))
	_, _ = conn.Write([]byte{'\n'})
}

// move puts the process pid in a new command group, where it is in the
// conversation's: one in a command's group already stays there, and one
// of another unit is not this runner's to move.
func (g *groups) move(pid int) error {
	if g.conversation == "" {
		return nil
	}
	from, err := groupOf(pid)
	if err != nil {
		return err
	}
	if from != g.conversation {
		return nil
	}
	dir, err := g.next()
	if err != nil {
		return err
	}

	return writeGroup(dir, "cgroup.procs", strconv.Itoa(pid))
}

// next is a command group, limited, that a process may be moved into. It
// first removes those that ended: the kernel removes none that holds a
// process.
func (g *groups) next() (string, error) {
	entries, err := os.ReadDir(g.dir)
	if err != nil {
		return "", err
	}
	held := 0
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), commandGroup) || entry.Name() == restGroup {
			continue
		}
		if err := os.Remove(filepath.Join(g.dir, entry.Name())); err != nil {
			held++
		}
	}
	name := restGroup
	if held < maxCommandGroups {
		g.made++
		name = commandGroup + strconv.Itoa(g.made)
	}
	dir := filepath.Join(g.dir, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return dir, nil
		}
		return "", err
	}
	if err := g.limit(dir); err != nil {
		_ = os.Remove(dir)
		return "", err
	}

	return dir, nil
}

// limit holds dir to what one command is: its memory, none of it on swap,
// ended whole when past it, and its CPUs where the controller is there.
func (g *groups) limit(dir string) error {
	if err := writeGroup(dir, "memory.max", strconv.FormatUint(g.limits.Command, 10)); err != nil {
		return err
	}
	// A kernel with no swap has no file for it.
	if err := writeGroup(dir, "memory.swap.max", "0"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeGroup(dir, "memory.oom.group", "1"); err != nil {
		return err
	}
	quota := strconv.Itoa(g.limits.CommandCPUs*cpuPeriod) + " " + strconv.Itoa(cpuPeriod)
	if err := writeGroup(dir, "cpu.max", quota); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

func (g *groups) close() { _ = g.listener.Close() }

// writeGroup writes value to the file of the control group at dir, which
// the kernel made: nothing is created.
func writeGroup(dir, file, value string) error {
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)

	return errors.Join(err, f.Close())
}

// groupOf is the control group of the process pid, as /proc names it.
func groupOf(pid int) (string, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	if err != nil {
		return "", err
	}
	for line := range bytes.Lines(raw) {
		if path, ok := bytes.CutPrefix(line, []byte("0::")); ok {
			return string(bytes.TrimSpace(path)), nil
		}
	}

	return "", errors.New("the host has no unified control group hierarchy")
}

// peerPID is the process at the other end of conn, as the kernel names it
// in this process's PID namespace.
func peerPID(conn net.Conn) (int, error) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, fmt.Errorf("%T is not a Unix socket's connection", conn)
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Ucred
	var readErr error
	if err := raw.Control(func(fd uintptr) {
		cred, readErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) //nolint:gosec // a descriptor fits
	}); err != nil {
		return 0, err
	}
	if readErr != nil {
		return 0, readErr
	}

	return int(cred.Pid), nil
}
