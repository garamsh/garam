package guest

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Shell runs the command line args hold, after asking the runner to move
// this process to a group of its own, in the shell the engine chose for
// it. It returns only where no shell could run the line, with the exit code a shell gives for that.
func Shell(args []string, stderr io.Writer) int {
	move(MoveDir + "/move.sock")
	line := strings.Join(args, " ")
	var err error
	for _, shell := range shellsFor(os.Getenv("SHELL")) {
		// Exec returns only on failure.
		err = syscall.Exec(shell, []string{shell, "-c", line}, os.Environ()) //nolint:gosec // the line is the engine's command
	}
	fmt.Fprintln(stderr, "garam: the command cannot start:", err)

	return 126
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

// move asks to be moved and waits for the answer. A runner that does not
// answer leaves the command where it is.
func move(socket string) {
	conn, err := net.DialTimeout("unix", socket, moveWait)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(moveWait))
	_, _ = conn.Read(make([]byte, 1))
}
