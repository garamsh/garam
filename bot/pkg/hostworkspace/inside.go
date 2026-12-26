package hostworkspace

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// ErrMounted is a folder with something mounted inside it, such as another disk. A removal would
// reach into what is mounted there.
var ErrMounted = errors.New("something is mounted inside the folder")

// mountPoints lists where this process sees something mounted, which a test replaces.
var mountPoints = systemMountPoints

// Mounted answers ErrMounted where something is mounted below dir. A folder that is not there holds
// nothing.
func Mounted(dir string) error {
	resolved, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	points, err := mountPoints()
	if err != nil {
		return fmt.Errorf("list what is mounted: %w", err)
	}
	for _, at := range points {
		if strings.HasPrefix(at, resolved+string(filepath.Separator)) {
			return fmt.Errorf("%w: %s", ErrMounted, at)
		}
	}

	return nil
}
