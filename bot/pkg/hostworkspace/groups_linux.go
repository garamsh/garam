package hostworkspace

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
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

	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// The groups a runner makes in its own control group (garam ADR-0469
// decision 1), each below the unit's.
const (
	// sandboxGroup holds what keeps the workspace, which no limit of a
	// group below the unit's ends (garam ADR-0472).
	sandboxGroup      = "sandbox"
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
// it once its command is over which limit ended it (garam ADR-0471). A
// caller chooses no more than whether it waits for room and whether it is
// big: never whose group, nor a limit's number.
type groups struct {
	log    *slog.Logger
	limits runnerGroups
	// dir is the unit's group as a path of the file system, and sandbox
	// and conversation those two groups as /proc names them.
	dir, sandbox, conversation string
	// made counts the command groups made so far, for their names.
	made     int
	listener net.Listener
	// stops is where what was ended for memory is kept, empty for nowhere.
	stops string
	// following bounds the commands served and waited for at once, and
	// waited counts those by their group.
	following chan struct{}
	closed    chan struct{}
	mu        sync.Mutex
	waited    map[string]int
	// moving has one command moved at a time, so that two never take one
	// group.
	moving sync.Mutex
}

// startGroups makes the sandbox's and the conversation's groups, puts this
// process in the sandbox's, so that what it starts is in it, and serves the
// moves into the other groups at socketDir. Where the groups cannot be made, the socket still answers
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

// make makes the two groups in this process's own, which has to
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
	sandbox, conversation := filepath.Join(g.dir, sandboxGroup), filepath.Join(g.dir, conversationGroup)
	for _, dir := range []string{sandbox, conversation} {
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	if err := writeGroup(sandbox, "cgroup.procs", strconv.Itoa(self)); err != nil {
		return err
	}
	g.sandbox, g.conversation = filepath.Join(own, sandboxGroup), filepath.Join(own, conversationGroup)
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
		select {
		case g.following <- struct{}{}:
			go func() {
				defer func() { <-g.following }()
				g.answer(conn, true)
			}()
		default:
			// Past the most, a command is moved at once and its end not
			// told of, so that a flood queues behind itself.
			g.answer(conn, false)
		}
	}
}

// request is what a caller says of its command.
type request struct{ big, waits, joins bool }

// answer serves one command: it waits for room where the command is one
// that does, moves the process that connected and tells it to go on. Where
// kept, it waits for the command's end.
func (g *groups) answer(conn net.Conn, kept bool) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(moveAnswer))
	asked, ok := readRequest(conn)
	if !ok {
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	peer, err := peerOf(conn)
	if err != nil {
		g.log.Warn("a command is not heard", "error", err)
		_, _ = io.WriteString(conn, guest.SayGo+"\n")
		return
	}
	defer func() { _ = unix.Close(peer.pidfd) }()

	if asked.joins {
		if err := g.join(peer); err != nil {
			g.log.Warn("what starts is not held to the conversation's limit", "error", err)
		}
		_ = conn.SetWriteDeadline(time.Now().Add(moveAnswer))
		_, _ = io.WriteString(conn, guest.SayGo+"\n")
		return
	}

	// The first byte a caller sends after its request says its command is
	// over. said is read once gone is closed.
	gone, said := make(chan struct{}), false
	if kept {
		go func() {
			defer close(gone)
			n, _ := conn.Read(make([]byte, 1))
			said = n == 1
		}()
	}
	say := func(line string) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(moveAnswer))
		_, err := io.WriteString(conn, line+"\n")
		return err == nil
	}

	// Said only where a group SIGKILL that misses the command is made up
	// for.
	if kept && g.conversation != "" {
		say(guest.SayOwn)
	}

	var held *roomAsked
	if asked.waits && kept {
		why, admitted := "", false
		if held, why, admitted = g.askRoom(peer, asked.big, gone, say); !admitted {
			say(guest.SayNo + why)
			return
		}
	}
	defer held.close()
	// One that went while it waited has nothing to move.
	select {
	case <-gone:
		return
	default:
	}

	g.moving.Lock()
	w, err := g.move(peer, asked.big)
	if w.dir != "" && kept {
		g.hold(w.dir)
	}
	g.moving.Unlock()
	if err != nil {
		g.log.Warn("a command is not moved to a group of its own", "error", err)
	}
	held.at(w.dir)
	if !say(guest.SayGo) || !kept {
		if kept && w.dir != "" {
			g.release(w.dir)
		}
		return
	}
	g.follow(conn, w, gone, &said)
}

// readRequest is the caller's first line, read a byte at a time so that
// nothing after it is taken.
func readRequest(conn net.Conn) (request, bool) {
	var line []byte
	one := make([]byte, 1)
	for len(line) < 16 {
		if n, err := conn.Read(one); n != 1 || err != nil {
			return request{}, false
		}
		if one[0] != '\n' {
			line = append(line, one[0])
			continue
		}
		switch string(line) {
		case guest.AskNow:
			return request{}, true
		case guest.AskWait:
			return request{waits: true}, true
		case guest.AskBig:
			return request{waits: true, big: true}, true
		case guest.AskJoin:
			return request{joins: true}, true
		}
		break
	}

	return request{}, false
}

// roomAsked is the connection to the daemon that counts an admitted
// command, nil where none does.
type roomAsked struct{ conn net.Conn }

func (r *roomAsked) at(dir string) {
	if r != nil && dir != "" {
		_, _ = io.WriteString(r.conn, roomAt+dir+"\n")
	}
}

func (r *roomAsked) close() {
	if r != nil {
		_ = r.conn.Close()
	}
}

// askRoom asks the daemon whether the command of peer starts, passing on
// what it says it waits for. With no daemon to ask, or one that goes while
// asked, the command is admitted. The wait ends where the caller does.
func (g *groups) askRoom(peer peer, big bool, gone <-chan struct{}, say func(string) bool) (*roomAsked, string, bool) {
	if g.limits.Room == "" || g.conversation == "" {
		return nil, "", true
	}
	conn, err := net.DialTimeout("unix", string(g.limits.Room), moveAnswer)
	if err != nil {
		return nil, "", true
	}
	held := &roomAsked{conn: conn}
	kind, bytes := roomUsual, g.limits.Command
	if big {
		kind, bytes = roomBig, g.limits.Big
	}
	from := roomNone
	if in, err := groupOf(peer.pid); err == nil && in != g.conversation {
		from = filepath.Join(cgroupRoot, in)
	}
	if _, err := io.WriteString(conn, kind+" "+strconv.FormatUint(bytes, 10)+" "+from+"\n"); err != nil {
		held.close()
		return nil, "", true
	}
	answered := make(chan struct{})
	defer close(answered)
	go func() {
		select {
		case <-gone:
			_ = conn.Close()
		case <-answered:
		}
	}()
	lines := bufio.NewReader(conn)
	for {
		line, err := lines.ReadString('\n')
		line = strings.TrimSuffix(line, "\n")
		switch {
		case err != nil:
			held.close()
			return nil, "", true
		case line == roomGo:
			return held, "", true
		case strings.HasPrefix(line, roomSay):
			say(guest.SayWords + strings.TrimPrefix(line, roomSay))
		case strings.HasPrefix(line, roomNo):
			held.close()
			return nil, strings.TrimPrefix(line, roomNo), false
		}
	}
}

// join puts the peer in the conversation's group, where it is in the
// sandbox's: one anywhere else would leave a command's limit by it.
func (g *groups) join(peer peer) error {
	if g.conversation == "" {
		return nil
	}
	from, err := groupOf(peer.pid)
	// The group read is the peer's only where it has not ended since.
	if err != nil || from != g.sandbox || ended(peer.pidfd) {
		return err
	}

	return writeGroup(filepath.Join(g.dir, conversationGroup), "cgroup.procs", strconv.Itoa(peer.pid))
}

// move puts the peer in a new command group, where it is in the
// conversation's, or, asked to be big, in a command's of this unit too,
// and answers that group. One of another unit is not this runner's to
// move.
func (g *groups) move(peer peer, big bool) (watched, error) {
	if g.conversation == "" {
		return watched{}, nil
	}
	if may, err := g.movable(peer.pid, big); err != nil || !may {
		return watched{}, err
	}
	dir, err := g.next(big)
	if err != nil {
		return watched{}, err
	}
	// A number is another process's once its own has ended and been waited
	// for, which making the group left time for: the group of the number
	// is read again, and then that the process which connected still has
	// it, right before the number is written.
	if may, err := g.movable(peer.pid, big); err != nil || !may {
		return watched{}, err
	}
	if ended(peer.pidfd) {
		return watched{}, nil
	}
	w := g.watch(dir)

	return w, writeGroup(dir, "cgroup.procs", strconv.Itoa(peer.pid))
}

func (g *groups) movable(pid int, big bool) (bool, error) {
	from, err := groupOf(pid)
	if err != nil {
		return false, err
	}
	if from == g.conversation {
		return true, nil
	}

	return big && filepath.Dir(from) == filepath.Dir(g.conversation) &&
		strings.HasPrefix(filepath.Base(from), commandGroup), nil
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
func (g *groups) next(big bool) (string, error) {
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
	if err := g.limit(dir, big); err != nil {
		_ = os.Remove(dir)
		return "", err
	}

	return dir, nil
}

// limit holds dir to what one command is, or one big: its memory, none of
// it on swap, ended whole when past it, and its CPUs where the controller
// is there.
func (g *groups) limit(dir string, big bool) error {
	memory, cpus := g.limits.Command, g.limits.CommandCPUs
	if big && g.limits.Big > 0 {
		memory, cpus = g.limits.Big, g.limits.BigCPUs
	}
	if err := writeGroup(dir, "memory.max", strconv.FormatUint(memory, 10)); err != nil {
		return err
	}
	// A kernel with no swap has no file for it.
	if err := writeGroup(dir, "memory.swap.max", "0"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeGroup(dir, "memory.oom.group", "1"); err != nil {
		return err
	}
	quota := strconv.Itoa(cpus*cpuPeriod) + " " + strconv.Itoa(cpuPeriod)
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
type peer struct {
	pid, pidfd int
	// byNumber is a descriptor opened by the peer's number, which may be another process's by then.
	byNumber bool
}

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
			found.byNumber = true
		}
	}); err != nil {
		return peer{}, err
	}

	return found, readErr
}
