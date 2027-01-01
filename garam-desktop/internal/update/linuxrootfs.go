package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/klauspost/compress/zstd"

	"github.com/garamsh/garam/lib/versions"
)

// largestUnpacked is the most that the file system of a Windows PC may be
// once unpacked.
const largestUnpacked = 16 << 30

// LinuxRootfs is the file system of garam's Linux as WSL imports it.
type LinuxRootfs struct {
	// Snapshot is the date it is of.
	Snapshot string
	// Reader is the tar of it, unpacked.
	io.Reader
	close func() error
}

// Close ends the reading.
func (r LinuxRootfs) Close() error { return r.close() }

// Rootfs is the file system of the list that Look kept, to import, once
// Bring has it whole. The file is held so that no program writes it, is
// checked against the list, and is then read from the same open file.
func (s *LinuxSystems) Rootfs() (_ LinuxRootfs, err error) {
	keys, err := s.keys()
	if err != nil {
		return LinuxRootfs{}, err
	}
	l, err := s.latest(keys)
	if err != nil {
		return LinuxRootfs{}, err
	}
	files, err := l.files("windows")
	if err != nil {
		return LinuxRootfs{}, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if l.Snapshot < l.Oldest {
		return LinuxRootfs{}, fmt.Errorf("%w: it is of %s, and the oldest that may start is of %s", ErrTooOld, l.Snapshot, l.Oldest)
	}
	if err := s.runs(l); err != nil {
		return LinuxRootfs{}, err
	}
	want := files[rootfsFile]
	f, err := openUnchanging(filepath.Join(s.folder, l.name(), rootfsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return LinuxRootfs{}, ErrNoSystem
	}
	if err != nil {
		return LinuxRootfs{}, fmt.Errorf("open the system: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, f.Close())
		}
	}()
	if err := holds(f, versions.Archive{Name: want.Name, Size: want.Size, SHA256: want.SHA256}); err != nil {
		return LinuxRootfs{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return LinuxRootfs{}, err
	}
	z, err := zstd.NewReader(f)
	if err != nil {
		return LinuxRootfs{}, fmt.Errorf("%w: %w", ErrChanged, err)
	}
	return LinuxRootfs{
		Snapshot: l.Snapshot,
		Reader:   &bounded{r: z, left: largestUnpacked},
		close: func() error {
			z.Close()
			return f.Close()
		},
	}, nil
}

// bounded reads r, and fails where it holds more than left bytes.
type bounded struct {
	r    io.Reader
	left int64
}

func (b *bounded) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return 0, fmt.Errorf("%w: the system unpacks to more than it may", ErrChanged)
	}
	return n, err
}
