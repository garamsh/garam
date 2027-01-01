//go:build unix

package linuxsetup

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// diskOf gives s a disk of the work of size bytes that a Linux made.
func diskOf(t *testing.T, s *Setup, size int64) {
	t.Helper()
	require.NoError(t, os.WriteFile(s.Files.Work(), nil, 0o600))
	require.NoError(t, os.Truncate(s.Files.Work(), size))
}

func TestDisk_OffersTheLargerSizesThatThePCHasRoomFor(t *testing.T) {
	s, p := setupOf(t)
	d, err := s.Disk()
	require.NoError(t, err)
	assert.Equal(t, Disk{}, d, "no disk")

	diskOf(t, s, 96<<30)
	p.free = 192 << 30
	d, err = s.Disk()
	require.NoError(t, err)
	assert.Equal(t, Disk{Size: 96 << 30, Choices: []int64{128 << 30, 192 << 30}}, d)
}

func TestGrow_EndsTheLinuxLengthensItsDiskAndStartsItAgain(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there = true, true
	diskOf(t, s, 64<<30)
	p.free = 128 << 30

	require.Error(t, s.Grow(t.Context(), 256<<30), "more than is free")
	require.Error(t, s.Grow(t.Context(), 100<<30), "not a size that is offered")
	assert.Empty(t, p.done())

	require.NoError(t, s.Grow(t.Context(), 128<<30))
	info, err := os.Stat(s.Files.Work())
	require.NoError(t, err)
	assert.Equal(t, int64(128<<30), info.Size())
	assert.Equal(t, []string{"stop", "start"}, p.done())
}

func TestGrow_StartsTheLinuxAgainWhereItsDiskCannotBeGrown(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there = true, true
	// One that is still to be made says so in its last block.
	diskOf(t, s, 64<<30)
	f, err := os.OpenFile(s.Files.Work(), os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteAt([]byte("garam-data: making"), 64<<30-4096)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	require.Error(t, s.Grow(t.Context(), 128<<30))
	assert.Equal(t, []string{"stop", "start"}, p.done())
}

func TestStatus_SaysStartingWhileTheDiskIsMadeLarger(t *testing.T) {
	s, _ := setupOf(t)
	s.setGrowing(true)
	assert.Equal(t, Status{State: Starting}, s.Status(t.Context()))
}

func TestGrow_SaysThatTheLinuxDidNotStartAndNotThatItsDiskWasNotGrown(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.starts = true, true, errors.New("it will not")
	// Nor does its login item start it.
	p.silent = true
	diskOf(t, s, 64<<30)
	p.free = 128 << 30

	require.NoError(t, s.Grow(t.Context(), 128<<30))

	assert.Equal(t, Status{State: Failed, Reason: NotStarted}, s.Status(t.Context()))
}

func TestGrow_StartsTheLinuxAgainWhereItWentOffThoughItsEndFailed(t *testing.T) {
	s, p := setupOf(t)
	p.here, p.there, p.gone = true, true, true
	p.stops = errors.New("it did not say that it ended")
	diskOf(t, s, 64<<30)
	p.free = 128 << 30

	require.Error(t, s.Grow(t.Context(), 128<<30))

	assert.Equal(t, []string{"stop", "start"}, p.done())
	assert.True(t, p.There())
	info, err := os.Stat(s.Files.Work())
	require.NoError(t, err)
	assert.Equal(t, int64(64<<30), info.Size(), "a disk is not grown under a holder that may have it")
}
