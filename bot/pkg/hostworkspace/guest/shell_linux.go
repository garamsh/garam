package guest

import (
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

// Shell runs the command line args hold in a group of its own, and says
// after it which limit ended it, where one did. It answers the exit code
// the line ended with. It stays in the conversation's group itself, so
// that what ends the command leaves it to say so.
func Shell(args []string, stderr io.Writer) int {
	// One socket for both: the child connects it, so the runner moves the
	// child, and this process asks on it what ended the command.
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return execLine(args, stderr)
	}
	socket := os.NewFile(uintptr(fd), "move")
	defer socket.Close()

	self, err := os.Executable()
	if err != nil {
		return execLine(args, stderr)
	}
	cmd := exec.Command(self, args...) //nolint:gosec // this program, with the engine's line
	cmd.Args[0] = MovedName
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{socket}
	// The command dies with this process, which the engine may end alone.
	// It has a process group of its own, so that a signal sent to this one's
	// does not reach it twice, and every one reaches it through here.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL, Setpgid: true}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return execLine(args, stderr)
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-signals:
				if sig, ok := s.(syscall.Signal); ok {
					_ = syscall.Kill(-cmd.Process.Pid, sig)
				}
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
	said := ended(fd)
	if !status.Signaled() {
		return status.ExitStatus()
	}
	if status.Signal() == syscall.SIGKILL && said != "" {
		fmt.Fprintln(stderr, "garam: "+said)
	}

	return 128 + int(status.Signal())
}

// Moved asks the runner, on the socket at descriptor 3, to move this process
// to a group of its own, and then runs the line args hold in its place. It
// returns only where no shell could run the line.
func Moved(args []string, stderr io.Writer) int {
	// Ignored where the system refuses it: the command runs all the same.
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte(commandScore), 0)
	move(movedSocket, MoveDir+"/move.sock")
	// The process that asks what ended the command keeps the socket, and
	// the command does not have it.
	unix.CloseOnExec(movedSocket)

	return execLine(args, stderr)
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

// ended tells the runner that the command of the connection fd is over and
// answers what it says ended it, empty where no limit did.
func ended(fd int) string {
	if _, err := unix.Write(fd, []byte{'\n'}); err != nil {
		return ""
	}
	said := make([]byte, 256)
	n, err := unix.Read(fd, said)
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

// move asks to be moved over the socket fd and waits for the answer. A
// runner that does not answer leaves the command where it is.
func move(fd int, socket string) {
	wait := unix.NsecToTimeval(moveWait.Nanoseconds())
	// The send's bound holds the connect too.
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &wait)
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait)
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: socket}); err != nil {
		return
	}
	_, _ = unix.Read(fd, make([]byte, 1))
}
