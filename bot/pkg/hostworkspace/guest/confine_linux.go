package guest

import (
	"path/filepath"

	"github.com/landlock-lsm/go-landlock/landlock"
)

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
	if err := landlock.V9.BestEffort().RestrictPaths(rules...); err != nil {
		return err
	}

	return landlock.V9.BestEffort().RestrictScoped()
}
