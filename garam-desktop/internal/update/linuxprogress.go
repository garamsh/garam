package update

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/garamsh/garam/lib/versions"
)

// Progress says how many bytes of the system of the list that Look kept
// are here, of how many. It can be asked while Bring runs, here or in
// another process, and holds no lock: a try that was ended goes on from
// what it counts.
func (s *LinuxSystems) Progress() (got, total int64, err error) {
	keys, err := s.keys()
	if err != nil {
		return 0, 0, err
	}
	l, err := s.kept(s.folder, keys)
	if err != nil {
		return 0, 0, fmt.Errorf("read the list of garam's Linux: %w", err)
	}
	files, err := l.files(s.system())
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	dirs := []string{filepath.Join(s.folder, l.name()), filepath.Join(s.folder, versions.Coming+l.name())}
	for name, f := range files {
		total += f.Size
		for _, dir := range dirs {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
				got += min(info.Size(), f.Size)
				break
			}
		}
	}
	return got, total, nil
}
