package guest

import (
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"time"
)

// Shell runs the command line args hold, after asking the runner to move
// this process to a group of its own. It returns only where no shell could
// run the line, with the exit code a shell gives for that.
func Shell(args []string, stderr io.Writer) int {
	move(MoveDir + "/move.sock")
	line := strings.Join(args, " ")
	var err error
	for _, shell := range []string{"/bin/bash", "/bin/sh"} {
		// Exec returns only on failure.
		err = syscall.Exec(shell, []string{shell, "-c", line}, os.Environ()) //nolint:gosec // the line is the engine's command
	}
	fmt.Fprintln(stderr, "garam: the command cannot start:", err)

	return 126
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
