package guest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Named is what the program does where it is run by one of the names a
// sandbox whose commands have groups runs it by, and false where name is
// none of them.
func Named(name string, args []string, stderr io.Writer) (int, bool) {
	switch {
	case name == ShellPath:
		return Shell(args, stderr), true
	case name == MovedName:
		return Moved(args, stderr), true
	case name == JoinName:
		return Joined(args, stderr), true
	case name == BigMovedName:
		return MovedBig(args, stderr), true
	case filepath.Base(name) == BigName:
		return Big(args, stderr), true
	}

	return 0, false
}

// Shell runs the command line args hold in a group of its own, and says
// after it which limit ended it, where one did. It answers the exit code
// the line ended with. It stays in the conversation's group itself, so
// that what ends the command leaves it to say so.
func Shell(args []string, stderr io.Writer) int {
	return beside(MovedName, args, stderr, execLine)
}

// Big runs the command args name, words and not a line, in a big group of
// its own, once there is room for one.
func Big(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: "+BigName+" <command> [arguments]")
		return 2
	}

	return beside(BigMovedName, args, stderr, execWords)
}

// beside runs this program by name as a child, which asks to be moved and
// then becomes the command args hold, and stays where it is itself. plain
// runs the command where no child can.
func beside(name string, args []string, stderr io.Writer, plain func([]string, io.Writer) int) int {
	// One socket for both: the child connects it, so the runner moves the
	// child, and this process asks on it what ended the command.
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return plain(args, stderr)
	}
	socket := os.NewFile(uintptr(fd), "move")
	defer socket.Close()

	self, err := os.Executable()
	if err != nil {
		return plain(args, stderr)
	}
	cmd := exec.Command(self, args...) //nolint:gosec // this program, with the engine's line
	cmd.Args[0] = name
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{socket}
	// The command dies with this process, which the engine may end alone.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return plain(args, stderr)
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-signals:
				pass(s, cmd.Process.Pid)
			case <-done:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(done)

	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		fmt.Fprintln(stderr, "garam: the command's end is not known:", err)
		return 126
	}
	// Told however the command ended: a runner ends what is left of one
	// whose caller went without saying so.
	said := ended(socket)
	if !status.Signaled() {
		return status.ExitStatus()
	}
	if status.Signal() == syscall.SIGKILL && said != "" {
		fmt.Fprintln(stderr, "garam: "+said)
	}

	return 128 + int(status.Signal())
}

// pass sends s on to the command of child where it has a process group of
// its own. One in this process's group was sent what this one was.
func pass(s os.Signal, child int) {
	sig, ok := s.(syscall.Signal)
	if group, err := syscall.Getpgid(child); ok && err == nil && group != syscall.Getpgrp() {
		_ = syscall.Kill(-group, sig)
	}
}

// Moved asks the runner, on the socket at descriptor 3, to move this
// process to a group of its own, waiting for room where the line is the
// shell tool's, and then runs the line args hold in its place. It returns
// only where the line was refused room or no shell could run it.
func Moved(args []string, stderr io.Writer) int {
	// Ignored where the system refuses it: the command runs all the same.
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte(commandScore), 0)
	kind := AskNow
	if shellTool.MatchString(strings.Join(args, " ")) {
		kind = AskWait
	}

	return moved(kind, args, stderr, execLine)
}

// Joined asks the runner, on a socket of its own, to move this process to
// the conversation's group and then becomes the command args name. It runs
// the command where it is if it is not heard.
func Joined(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		return 2
	}
	if fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0); err == nil {
		move(fd, MoveDir+"/move.sock", AskJoin, stderr)
		_ = unix.Close(fd)
	}

	return execWords(args, stderr)
}

// MovedBig is Moved of a command asked to be big.
func MovedBig(args []string, stderr io.Writer) int {
	return moved(AskBig, args, stderr, execWords)
}

func moved(kind string, args []string, stderr io.Writer, run func([]string, io.Writer) int) int {
	if !move(movedSocket, MoveDir+"/move.sock", kind, stderr) {
		return exitNoRoom
	}
	// The process that asks what ended the command keeps the socket, and
	// the command does not have it.
	unix.CloseOnExec(movedSocket)

	return run(args, stderr)
}

// execWords runs the command args name in this process's place.
func execWords(args []string, stderr io.Writer) int {
	path, err := exec.LookPath(args[0])
	if err == nil {
		err = syscall.Exec(path, args, os.Environ()) //nolint:gosec // the engine's command
	}
	fmt.Fprintln(stderr, "garam: the command cannot start:", err)

	return 127
}

// movedSocket is the descriptor of the socket Moved is given.
const movedSocket = 3

// execLine runs the line args hold in this process's place, in the shell the
// engine chose for it. It returns only where no shell could run the line,
// with the exit code a shell gives for that.
func execLine(args []string, stderr io.Writer) int {
	line := strings.Join(args, " ")
	var err error
	for _, shell := range shellsFor(os.Getenv("SHELL")) {
		// Exec returns only on failure.
		err = syscall.Exec(shell, []string{shell, "-c", line}, os.Environ()) //nolint:gosec // the line is the engine's command
	}
	fmt.Fprintln(stderr, "garam: the command cannot start:", err)

	return 126
}

// ended tells the runner that the command of socket's connection is over
// and answers what it says ended it, empty where no limit did.
func ended(socket *os.File) string {
	// Through the file, which reads again where a signal ends the read:
	// one with a timeout is never restarted by the system, and the runtime
	// signals its own threads.
	if _, err := socket.Write([]byte{'\n'}); err != nil {
		return ""
	}
	said := make([]byte, 256)
	n, err := socket.Read(said)
	if err != nil || n <= 0 {
		return ""
	}

	return strings.TrimSpace(string(said[:n]))
}

// shellsFor are the shells a line is tried in: the engine's choice first,
// which it names in SHELL and whose snapshot the line reads, where it is a
// bash or a zsh.
func shellsFor(chosen string) []string {
	shells := []string{"/bin/bash", "/bin/sh"}
	if name := filepath.Base(chosen); filepath.IsAbs(chosen) && (name == "bash" || name == "zsh") {
		return append([]string{chosen}, shells...)
	}

	return shells
}

// move asks the runner at socket, on the descriptor fd, to move this
// process, and answers false where the command was refused room. A command
// that is not heard of, or not answered, runs where it is.
func move(fd int, socket, kind string, stderr io.Writer) bool {
	wait := unix.NsecToTimeval(moveWait.Nanoseconds())
	// The send's bound holds the connect too.
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &wait)
	if kind != AskNow && kind != AskJoin {
		wait = unix.NsecToTimeval(roomWait[kind].Nanoseconds())
	}
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait)
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: socket}); err != nil {
		return true
	}
	if _, err := unix.Write(fd, []byte(kind+"\n")); err != nil {
		return true
	}
	// A byte at a time: what follows the answer is the parent's to read.
	var line []byte
	one := make([]byte, 1)
	for {
		n, err := unix.Read(fd, one)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || n != 1 {
			return true
		}
		if one[0] != '\n' {
			line = append(line, one[0])
			continue
		}
		said := string(line)
		line = line[:0]
		switch {
		case said == SayGo:
			return true
		case said == SayOwn:
			// A group of its own, so that a signal sent to the parent's
			// group reaches the command once, through the parent.
			_ = syscall.Setpgid(0, 0)
		case strings.HasPrefix(said, SayWords):
			fmt.Fprintln(stderr, "garam: "+strings.TrimPrefix(said, SayWords))
		case strings.HasPrefix(said, SayNo):
			fmt.Fprintln(stderr, "garam: "+strings.TrimPrefix(said, SayNo))
			return false
		}
	}
}
