package linuxsetup

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// largest are the sizes a person may raise the disk of the work to
// (ADR-0477 decision 35).
var largest = []int64{96 << 30, 128 << 30, 192 << 30, 256 << 30, 384 << 30, 512 << 30}

// Disk is the largest size of the disk of the work, in bytes.
type Disk struct {
	// Size is 0 where there is no disk.
	Size int64 `json:"size"`
	// Choices are the sizes it can be made, each larger than it is and
	// no larger than the room that is free on the PC.
	Choices []int64 `json:"choices"`
	// Growing says that it is being made larger.
	Growing bool `json:"growing"`
}

// Disk is the disk of the work as it is now.
func (s *Setup) Disk() (Disk, error) {
	s.mu.Lock()
	growing := s.growing
	s.mu.Unlock()
	// WSL sizes a Windows PC's disk, and Work is no disk there.
	if s.Files.Distributions != nil {
		return Disk{}, nil
	}
	info, err := os.Lstat(s.Files.Work())
	if errors.Is(err, fs.ErrNotExist) || s.Files.removing() {
		return Disk{}, nil
	}
	if err != nil {
		return Disk{}, err
	}
	free, err := s.Free()
	if err != nil {
		return Disk{}, err
	}
	d := Disk{Size: info.Size(), Growing: growing}
	for _, size := range largest {
		if size > d.Size && size <= free {
			d.Choices = append(d.Choices, size)
		}
	}
	return d, nil
}

var errSize = errors.New("the disk of the work cannot be made that size")

// Grow makes the disk of the work size bytes, one of Disk's Choices. The
// Linux is ended for it and started again, grown or not. Its error says
// that the disk was not grown; Status says that the Linux did not start.
func (s *Setup) Grow(ctx context.Context, size int64) error {
	d, err := s.Disk()
	if err != nil {
		return err
	}
	if !slices.Contains(d.Choices, size) {
		return errSize
	}
	release, err := s.alone()
	if err != nil {
		return err
	}
	// Kept after release, which forgets the failure before it.
	var unstarted error
	defer func() {
		if unstarted != nil {
			s.Log.Warn("garam's Linux did not start again", "error", unstarted)
			s.mu.Lock()
			defer s.mu.Unlock()
			s.reason = reasonOf(unstarted)
		}
	}()
	defer release()
	s.setGrowing(true)
	defer s.setGrowing(false)
	// A PC whose holder never ran has no folder of the lock.
	if err := os.MkdirAll(string(s.Files.Folder), 0o700); err != nil {
		return err
	}
	ran := s.Holding.There()
	failed := s.Holding.Stop(ctx)
	if failed == nil {
		failed = holder.GrowWork(ctx, s.Files.Folder, s.Files.Work(), size)
	}
	// One that failed to end may be off all the same.
	if ran {
		unstarted = s.start(ctx)
	}
	return failed
}

func (s *Setup) setGrowing(growing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.growing = growing
}
