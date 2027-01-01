//go:build unix

package bridge_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// disk is the work of a Linux.
func disk(t *testing.T) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "work.img")
	require.NoError(t, os.WriteFile(at, []byte("work"), 0o600))
	return at
}

// machine has the disk at work as a machine that runs has it, in a process
// that is not the holder's.
func machine(t *testing.T, work string) (ends func()) {
	t.Helper()
	file, err := os.Open(work) //nolint:gosec // the test's own
	require.NoError(t, err)
	require.NoError(t, syscall.Flock(int(file.Fd()), syscall.LOCK_EX))
	return func() { _ = file.Close() }
}

// A machine outlives the holder that was killed for a moment, and is all
// that is left to say so.
func TestOff_IsNotSaidOfAMachineThatHasItsDiskStill(t *testing.T) {
	f, work := bridge.Folder(folder(t)), disk(t)
	release, err := f.Runs(t.Context(), work)
	require.NoError(t, err)
	ends := machine(t, work)
	require.NoError(t, release())
	assert.False(t, f.Off())

	back := bridge.SetLingers(50 * time.Millisecond)
	_, err = f.Runs(t.Context(), work)
	back()
	require.ErrorIs(t, err, bridge.ErrRuns)
	assert.False(t, f.Off(), "a holder that started none says nothing of the one that runs")

	time.AfterFunc(100*time.Millisecond, ends)
	release, err = f.Runs(t.Context(), work)
	require.NoError(t, err, "it waits for one that is about to be gone")
	require.NoError(t, release())
	assert.True(t, f.Off())

	require.NoError(t, os.Remove(work))
	assert.False(t, f.Off(), "a disk that is not there says nothing")
	for _, none := range []string{work, "work.img", ""} {
		_, err = f.Runs(t.Context(), none)
		require.Error(t, err, none)
	}
}

// A holder writes over its lock, so a link there would lose what it is to.
func TestRuns_WritesOverNothingInPlaceOfItsLock(t *testing.T) {
	work := disk(t)
	for name, put := range map[string]func(at string) error{
		"a link":        func(at string) error { return os.Symlink(work, at) },
		"a link to one": func(at string) error { return os.Symlink(filepath.Join(filepath.Dir(at), "gone"), at) },
		"a pipe":        func(at string) error { return syscall.Mkfifo(at, 0o600) },
	} {
		f := bridge.Folder(folder(t))
		require.NoError(t, put(filepath.Join(string(f), "linux.lock")), name)
		_, err := f.Runs(t.Context(), work)
		require.Error(t, err, name)
		assert.False(t, f.Off(), name)
		assert.NoFileExists(t, filepath.Join(string(f), "gone"), name)
	}
	kept, err := os.ReadFile(work) //nolint:gosec // the test's own
	require.NoError(t, err)
	assert.Equal(t, "work", string(kept))
}

func TestOff_IsKnownOnceTheHolderSaysSo(t *testing.T) {
	f, work := bridge.Folder(folder(t)), disk(t)
	assert.False(t, f.Off(), "no Linux ran here yet, or the folder was emptied under one")
	assert.NoFileExists(t, filepath.Join(string(f), "linux.lock"), "a look makes none")

	release, err := f.Runs(t.Context(), work)
	require.NoError(t, err)
	assert.False(t, f.Off())
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = f.Runs(ctx, work)
	require.ErrorIs(t, err, context.DeadlineExceeded, "another holder")
	back := bridge.SetLingers(50 * time.Millisecond)
	_, err = f.Runs(t.Context(), work)
	back()
	require.ErrorIs(t, err, bridge.ErrRuns, "another holder that goes on, where the caller sets no end")

	require.NoError(t, release())
	assert.True(t, f.Off())
	assert.True(t, f.Off(), "a look leaves it as it is")
	release, err = f.Runs(t.Context(), work)
	require.NoError(t, err)
	assert.False(t, f.Off())

	require.NoError(t, os.Remove(filepath.Join(string(f), "linux.lock")))
	assert.False(t, f.Off(), "the Linux runs on")
	require.NoError(t, release())

	require.NoError(t, os.WriteFile(filepath.Join(string(f), "linux.lock"), nil, 0o600))
	assert.False(t, f.Off(), "it names no Linux")
	require.NoError(t, os.WriteFile(filepath.Join(string(f), "linux.lock"), []byte(work), 0o600))
	require.True(t, f.Off(), "control")
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	assert.False(t, f.Off(), "anyone may have put it there")
	_, err = f.Runs(t.Context(), work)
	assert.Error(t, err)
}

// A folder that is emptied while the Linux runs has the lock again, and no
// other holder's word that its own ended is taken for this one's.
func TestOff_IsNotSaidOfALinuxWhoseLockWasRemoved(t *testing.T) {
	t.Cleanup(bridge.SetStays(20 * time.Millisecond))
	f, work := bridge.Folder(folder(t)), disk(t)
	at := filepath.Join(string(f), "linux.lock")
	release, err := f.Runs(t.Context(), work)
	require.NoError(t, err)

	for range 20 {
		require.NoError(t, os.Remove(at))
		for limit := time.Now().Add(5 * time.Second); ; {
			require.False(t, f.Off(), "as it is made")
			if _, err := os.Stat(at); err == nil {
				break
			}
			require.True(t, time.Now().Before(limit), "it is not made anew")
		}
	}
	assert.Never(t, f.Off, 100*time.Millisecond, time.Millisecond)

	require.NoError(t, os.Remove(at))
	// It waits where the first made the lock anew before it came.
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	other, err := f.Runs(ctx, work)
	if err == nil { // it was there before the lock was made anew
		require.NoError(t, other())
	} else {
		require.ErrorIs(t, err, context.DeadlineExceeded)
	}
	require.Eventually(t, func() bool { return !f.Off() }, 5*time.Second, time.Millisecond)
	assert.Never(t, f.Off, 100*time.Millisecond, time.Millisecond)

	require.NoError(t, release())
	require.NoError(t, release(), "again")
	assert.True(t, f.Off())
	left, err := os.ReadDir(string(f))
	require.NoError(t, err)
	assert.Len(t, left, 1, "the lock alone")
}

// A holder that is killed says nothing any more.
func TestOff_IsKnownOfAHolderThatWasKilled(t *testing.T) {
	if dir := os.Getenv("GARAM_TEST_HOLDER"); dir != "" {
		_, err := bridge.Folder(dir).Runs(t.Context(), os.Getenv("GARAM_TEST_WORK"))
		require.NoError(t, err)
		_, _ = os.Stdout.WriteString("runs\n")
		select {}
	}
	f, work := bridge.Folder(folder(t)), disk(t)
	holder := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$") //nolint:gosec,noctx // this test
	holder.Env = append(os.Environ(), "GARAM_TEST_HOLDER="+string(f), "GARAM_TEST_WORK="+work)
	out, err := holder.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, holder.Start())
	t.Cleanup(func() { _ = holder.Process.Kill() })
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err, line)
	require.False(t, f.Off())
	require.NoError(t, holder.Process.Kill())
	_ = holder.Wait()
	assert.True(t, f.Off())
}

// A number that is left would name another program once the system gave
// it out again, and the next holder to begin would be read as it.
func TestAlone_LeavesNoProcessNumberBehind(t *testing.T) {
	f := bridge.Folder(t.TempDir())
	require.NoError(t, os.Chmod(string(f), 0o700)) //nolint:gosec // a folder
	release, err := f.Alone(t.Context())
	require.NoError(t, err)
	pid, there := f.Holder()
	assert.True(t, there)
	assert.Equal(t, os.Getpid(), pid)
	require.NoError(t, release())
	found, err := os.ReadFile(filepath.Join(string(f), "holder.lock"))
	require.NoError(t, err)
	assert.Empty(t, found)
}

// What one holder was told is not said of the next, and nothing is said of
// one that is gone.
func TestEnding_IsSaidOfTheHolderThatWasToldAlone(t *testing.T) {
	f := bridge.Folder(folder(t))
	release, err := f.Alone(t.Context())
	require.NoError(t, err)
	assert.False(t, f.Ending())
	require.NoError(t, f.Ends(os.Getpid()+1))
	assert.False(t, f.Ending(), "another was told")
	require.NoError(t, f.Ends(os.Getpid()))
	assert.True(t, f.Ending())
	require.NoError(t, release())
	assert.False(t, f.Ending())

	release, err = f.Alone(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, release()) }()
	assert.False(t, f.Ending(), "of the same number")
}
