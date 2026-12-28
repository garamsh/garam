package guest

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// unreadable keeps the helper's memory, environment and descriptors from the other programs of its user, the
// workspace's own among them. What it starts is its own program again, and the user's to read.
func unreadable() error {
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return fmt.Errorf("keep the helper's memory to itself: %w", err)
	}

	return nil
}

// unprivilegedPortStart is the sysctl that sets the lowest port an unprivileged process binds, per
// network namespace.
const unprivilegedPortStart = "/proc/sys/net/ipv4/ip_unprivileged_port_start"

// network brings the namespace's loopback up and lets any port be bound in it, neither where
// --host-network says the namespace is the host's, has no link followed in
// the folders of --no-links, and replaces the helper with args after "--": the bubblewrap that builds
// the workspace, which is given the filter that refuses io_uring and vsock, and has an empty session keyring of its own
// and is refused the kernel's key calls by that filter too, unless --key-calls leaves them open.
func network(args []string) error {
	var noLinks listFlag
	var openKeyCalls, hostNetwork bool
	flags := flag.NewFlagSet("net", flag.ContinueOnError)
	flags.SetOutput(stdio)
	flags.Var(&noLinks, "no-links", "a folder no link is followed in, wherever the workspace shows it, repeated for each")
	flags.BoolVar(&openKeyCalls, "key-calls", false, "leave the kernel's key calls open to the workspace")
	flags.BoolVar(&hostNetwork, "host-network", false, "the network is the host's: it is left as it is")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if args = flags.Args(); len(args) < 1 {
		return errors.New("net: usage: net [--no-links <folder>]... [--key-calls] [--host-network] -- <bwrap> <args>")
	}
	for _, dir := range noLinks {
		if err := mountWithoutLinks(dir); err != nil {
			return fmt.Errorf("net: %w", err)
		}
	}
	if !hostNetwork {
		if err := ownNetwork(); err != nil {
			return fmt.Errorf("net: %w", err)
		}
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("net: %w", err)
	}
	if !openKeyCalls {
		runtime.LockOSThread() // a session keyring is its thread's, and the program goes on from this one
		if err := newSessionKeyring(); err != nil {
			return fmt.Errorf("net: %w", err)
		}
	}
	filter, err := callFilter(openKeyCalls)
	if err != nil {
		return fmt.Errorf("net: refuse system calls: %w", err)
	}
	args = slices.Insert(args, 1, "--seccomp", strconv.Itoa(filter))

	return syscall.Exec(path, args, os.Environ()) //nolint:gosec // the provider names the program
}

// ownNetwork readies the namespace's own network.
func ownNetwork() error {
	if err := loopbackUp(); err != nil {
		return fmt.Errorf("bring loopback up: %w", err)
	}

	return os.WriteFile(unprivilegedPortStart, []byte("0"), 0)
}

// mountWithoutLinks mounts dir over itself so that the kernel follows no link in it. bubblewrap's own
// bind of dir keeps that, since it sets a mount's flags anew only where one it asks for is missing:
// nosuid and nodev are therefore set here.
func mountWithoutLinks(dir string) error {
	if err := unix.Mount(dir, dir, "", unix.MS_BIND, ""); err != nil {
		return fmt.Errorf("mount %s: %w", dir, err)
	}
	flags := uintptr(unix.MS_BIND | unix.MS_REMOUNT | unix.MS_NOSUID | unix.MS_NODEV | unix.MS_NOSYMFOLLOW)
	var stat unix.Statfs_t
	if err := unix.Statfs(dir, &stat); err != nil {
		return fmt.Errorf("mount %s: %w", dir, err)
	}
	// A flag of the host's own mount that this namespace may not drop is given again.
	for has, set := range map[int64]uintptr{
		unix.ST_NOEXEC: unix.MS_NOEXEC, unix.ST_NOATIME: unix.MS_NOATIME, unix.ST_NODIRATIME: unix.MS_NODIRATIME, unix.ST_RELATIME: unix.MS_RELATIME,
	} {
		if stat.Flags&has != 0 {
			flags |= set
		}
	}
	if err := unix.Mount("", dir, "", flags, ""); err != nil {
		return fmt.Errorf("mount %s so that no link is followed in it: %w", dir, err)
	}

	return nil
}

// statNoSymFollow is statfs's flag of a mount no link is followed in, ST_NOSYMFOLLOW of the kernel's
// linux/statfs.h.
const statNoSymFollow = 0x2000

// checkNoLinks refuses a folder a link would be followed in: a kernel older than Linux 5.10 takes the
// mount's flag and does nothing, and a bubblewrap may drop it.
func checkNoLinks(dirs []string) error {
	for _, dir := range dirs {
		var stat unix.Statfs_t
		if err := unix.Statfs(dir, &stat); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		if stat.Flags&statNoSymFollow == 0 {
			return fmt.Errorf("the kernel would follow a link in %s; that takes Linux 5.10 or later", dir)
		}
	}

	return nil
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
