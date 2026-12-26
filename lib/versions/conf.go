package versions

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"strings"
)

// ConfPath is the file an administrator turns updates in the app off
// in.
const ConfPath = "/etc/garam/update.conf"

// Allowed says whether updates in the app are on, by the
// administrator's file at path. A line `in-app-updates = on`
// or no such line leaves updates in the app on, and any other value, or
// a file that cannot be read, turns them off.
func Allowed(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the administrator's file
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	on := true
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		key, value, _ := strings.Cut(lines.Text(), "=")
		if strings.TrimSpace(key) == "in-app-updates" {
			on = strings.TrimSpace(value) == "on"
		}
	}
	return on && lines.Err() == nil
}
