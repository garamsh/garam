//go:build !windows

package tokenbroker

import "os"

// ownersAlone says whether dir is closed to everyone but its owner.
func ownersAlone(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.Mode().Perm()&0o077 == 0
}
