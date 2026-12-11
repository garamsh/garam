package main

import (
	"io"
	"net"
	"strings"
	"time"
)

// connect exits 0 where a TCP connection to args[0], a host:port, opens within five seconds, or a
// connection to the Unix socket at args[0] where it is an absolute path, and 1 with why on errOut
// where it does not. With args[1] the socket is bound to that interface first, which a process with
// no capability may do.
func connect(args []string, errOut io.Writer) int {
	if len(args) < 1 || len(args) > 2 {
		_, _ = io.WriteString(errOut, "usage: connect <host:port|/path> [interface]\n")
		return 2
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	if len(args) == 2 {
		dialer.Control = bindTo(args[1])
	}
	network := "tcp"
	if strings.HasPrefix(args[0], "/") {
		network = "unix"
	}
	conn, err := dialer.Dial(network, args[0])
	if err != nil {
		_, _ = io.WriteString(errOut, err.Error()+"\n")
		return 1
	}
	_ = conn.Close()

	return 0
}
