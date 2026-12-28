package guest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

// confineAndRestart confines the helper and starts the stage again in its place, args being the
// stage's own and the tail of the process's. Below Landlock ABI 8 the kernel confines one thread at
// a time, each in a domain of its own, and refuses a signal from one thread to what another of them
// started. Exec keeps the domain of the thread that asks for it, so the stage started again holds one
// for all its threads. It returns only on a failure.
func confineAndRestart(cfg serveConfig, args []string) error {
	if err := confine(cfg.writable, cfg.egress, cfg.socketDirs); err != nil {
		return fmt.Errorf("confine: %w", err)
	}
	argv := slices.Insert(slices.Clone(os.Args), len(os.Args)-len(args), "--"+confinedFlag)
	if err := syscall.Exec("/proc/self/exe", argv, os.Environ()); err != nil {
		return fmt.Errorf("start again confined: %w", err)
	}

	return nil
}

// restarted gives the stage started again what exec dropped: the signal that ends it with its parent,
// which the kernel keeps for a thread and bubblewrap asked for on another.
func restarted() error {
	return unix.Prctl(unix.PR_SET_PDEATHSIG, uintptr(unix.SIGKILL), 0, 0, 0)
}

// confine restricts the helper, and everything it starts from then on, to reading and running what
// the sandbox shows and writing under writable alone. The sandbox's own /dev and /proc stay
// writable, for the null device, terminals and a process's own settings, and a file may move between
// writable directories. Where the kernel restricts Unix sockets by path (ABI 9), the workspace
// connects to the one egress names, whose server, the egress proxy, runs on the host outside the
// domain, and to those in socketDirs, whose servers the provider's caller runs (interface 3's
// SOCK-1), and to none other outside it. Where the kernel offers Landlock's scoping (ABI 6), the
// workspace reaches no abstract Unix socket and signals no process outside its own domain. Landlock
// versions the kernel lacks are dropped, not refused: the mounts the sandbox builds are the first
// wall, and Landlock the second (ADR-0220).
func confine(writable []string, egress string, socketDirs []string) error {
	rules := []landlock.Rule{
		landlock.RODirs("/"),
		landlock.RWDirs("/dev").WithIoctlDev(),
		landlock.RWDirs(append([]string{"/proc"}, writable...)...).WithRefer(),
	}
	if egress != "" {
		rules = append(rules, landlock.RODirs(filepath.Dir(egress)).WithResolveUnix())
	}
	if len(socketDirs) > 0 {
		rules = append(rules, landlock.RODirs(socketDirs...).WithResolveUnix())
	}
	// One ruleset for both: Linux 7.0 refuses every move between two directories, with EXDEV, to a
	// process that is under a ruleset of the scopes alone too.
	both := landlock.Config{HandledAccessFS: landlock.V9.HandledAccessFS, Scoped: landlock.V9.Scoped}

	return both.BestEffort().Restrict(rules...)
}
