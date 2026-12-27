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
	"sync"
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
	// acceptAgain is how long the socket waits after an accept that
	// failed, so that one that goes on failing does not spin.
	acceptAgain = 100 * time.Millisecond
)

// groups are a runner's control groups, and the socket a command of its
// sandbox asks to be moved through. The socket moves its caller, and tells
// it once its command is over which limit ended it (garam ADR-0471): the
// first byte says only that it is over, so a caller chooses neither the
// group nor its limit.
type groups struct {
	log    *slog.Logger
	limits runnerGroups
	// dir is the unit's group as a path of the file system, and
	// conversation the conversation's as /proc names it.
	dir, conversation string
	// made counts the command groups made so far, for their names.
	made     int
	listener net.Listener
	// stops is where what was ended for memory is kept, empty for nowhere.
	stops string
	// following bounds the commands whose end is waited for, and waited
	// counts them by their group.
	following chan struct{}
	closed    chan struct{}
	mu        sync.Mutex
	waited    map[string]int
}

// startGroups makes the conversation's group, puts this process in it, so
// that what it starts is in it, and serves the moves of commands at
// socketDir. Where the groups cannot be made, the socket still answers
// and moves nothing: the unit's own limit holds all of it.
func startGroups(limits runnerGroups, socketDir, stops string, log *slog.Logger) (*groups, error) {
	g := &groups{
		log: log, limits: limits, stops: stops,
		following: make(chan struct{}, maxFollowed), closed: make(chan struct{}), waited: map[string]int{},
	}
	listener, err := net.Listen("unix", filepath.Join(socketDir, moveSocketName))
	if err != nil {
		return nil, fmt.Errorf("the socket of commands' groups: %w", err)
	}
	g.listener = ownAccount{Listener: listener, log: log}
	if err := g.make(); err != nil {
		log.Warn("the commands' groups cannot be made; the unit's limit holds them all", "error", err)
		g.conversation = ""
	} else {
		go g.watchConversation(filepath.Join(g.dir, conversationGroup))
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
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			g.log.Warn("a command is not heard", "error", err)
			time.Sleep(acceptAgain)
			continue
		}
		// One at a time, so that two commands never take one group and a
		// sandbox that connects in a flood queues behind itself.
		g.answer(conn)
	}
}

// answer moves the process that connected and then tells it to go on. A
// moved one's connection is kept until its command is over.
func (g *groups) answer(conn net.Conn) {
	var w watched
	peer, err := peerOf(conn)
	if err == nil {
		w, err = g.move(peer)
		_ = unix.Close(peer.pidfd)
	}
	if err != nil {
		g.log.Warn("a command is not moved to a group of its own", "error", err)
	}
	follow := false
	if w.dir != "" {
		select {
		case g.following <- struct{}{}:
			follow = true
			g.hold(w.dir)
		default:
		}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(moveAnswer))
	_, _ = conn.Write([]byte{'\n'})
	if follow {
		go g.follow(conn, w)
		return
	}
	_ = conn.Close()
}

// move puts the peer in a new command group, where it is in the
// conversation's, and answers that group: one in a command's group already
// stays there, and one of another unit is not this runner's to move.
func (g *groups) move(peer peer) (watched, error) {
	if g.conversation == "" {
		return watched{}, nil
	}
	if in, err := g.inConversation(peer.pid); err != nil || !in {
		return watched{}, err
	}
	dir, err := g.next()
	if err != nil {
		return watched{}, err
	}
	// A number is another process's once its own has ended and been waited
	// for, which making the group left time for: the group of the number
	// is read again, and then that the process which connected still has
	// it, right before the number is written.
	if in, err := g.inConversation(peer.pid); err != nil || !in {
		return watched{}, err
	}
	if ended(peer.pidfd) {
		return watched{}, nil
	}
	w := g.watch(dir)

	return w, writeGroup(dir, "cgroup.procs", strconv.Itoa(peer.pid))
}

func (g *groups) inConversation(pid int) (bool, error) {
	from, err := groupOf(pid)

	return from == g.conversation, err
}

// ended reports whether the process of pidfd has ended, or cannot be told
// to run.
func ended(pidfd int) bool {
	fds := []unix.PollFd{{Fd: int32(pidfd), Events: unix.POLLIN}} //nolint:gosec // a descriptor fits
	for {
		n, err := unix.Poll(fds, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err != nil || n != 0
	}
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
		dir := filepath.Join(g.dir, entry.Name())
		if g.isHeld(dir) || os.Remove(dir) != nil {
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

func (g *groups) close() {
	close(g.closed)
	_ = g.listener.Close()
}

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

// peer is the process at the other end of a connection: its number, as the
// kernel names it in this process's PID namespace, and a descriptor that
// stays its own when the number does not.
type peer struct{ pid, pidfd int }

// peerOf is the process at the other end of conn. The caller closes its
// descriptor.
func peerOf(conn net.Conn) (peer, error) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return peer{}, fmt.Errorf("%T is not a Unix socket's connection", conn)
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return peer{}, err
	}
	var found peer
	var readErr error
	if err := raw.Control(func(fd uintptr) {
		socket := int(fd) //nolint:gosec // a descriptor fits
		var cred *unix.Ucred
		if cred, readErr = unix.GetsockoptUcred(socket, unix.SOL_SOCKET, unix.SO_PEERCRED); readErr != nil {
			return
		}
		found.pid = int(cred.Pid)
		found.pidfd, readErr = unix.GetsockoptInt(socket, unix.SOL_SOCKET, unix.SO_PEERPIDFD)
		// A kernel before 6.5 has no descriptor of the peer itself.
		if errors.Is(readErr, unix.ENOPROTOOPT) {
			found.pidfd, readErr = unix.PidfdOpen(found.pid, 0)
		}
	}); err != nil {
		return peer{}, err
	}

	return found, readErr
}
