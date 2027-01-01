package hostworkspace

import (
	"crypto/sha1" //nolint:gosec // opencode names a folder by it; it guards nothing
	"encoding/hex"
)

// snapshotName is the folder opencode keeps a worktree's snapshots in.
func snapshotName(worktree string) string {
	sum := sha1.Sum([]byte(worktree)) //nolint:gosec // as above

	return hex.EncodeToString(sum[:])
}
