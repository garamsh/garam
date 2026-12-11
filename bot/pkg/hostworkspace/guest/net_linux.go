package guest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// unprivilegedPortStart is the sysctl that sets the lowest port an unprivileged process binds, per
// network namespace.
const unprivilegedPortStart = "/proc/sys/net/ipv4/ip_unprivileged_port_start"

// network brings the namespace's loopback up, lets any port be bound in it, and replaces the helper
// with args after "--": the bubblewrap that builds the workspace.
func network(args []string) error {
	if len(args) < 2 || args[0] != "--" {
		return errors.New("net: usage: net -- <bwrap> <args>")
	}
	if err := loopbackUp(); err != nil {
		return fmt.Errorf("net: bring loopback up: %w", err)
	}
	if err := os.WriteFile(unprivilegedPortStart, []byte("0"), 0); err != nil {
		return fmt.Errorf("net: %w", err)
	}
	path, err := exec.LookPath(args[1])
	if err != nil {
		return fmt.Errorf("net: %w", err)
	}

	return syscall.Exec(path, args[1:], os.Environ()) //nolint:gosec // the provider names the program
}

// loopbackUp sets lo up, as `ip link set lo up` does.
func loopbackUp() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	ifr, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return err
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP)

	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr)
}
