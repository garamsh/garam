package hostworkspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestUnsaved_ACloneIsProvedUntilItHoldsSomethingOfItsOwn(t *testing.T) {
	p, _, copied := cloned(t)
	_, _, err := p.Unsaved(t.Context(), "worker")
	require.ErrorIs(t, err, ErrRunning)
	_, err = p.Stop(t.Context(), "worker", time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "worker", v1alpha1.PhaseStopped)

	got, _, err := p.Unsaved(t.Context(), "worker")

	require.NoError(t, err)
	assert.True(t, got.Proved, "%+v", got)
	require.NotEmpty(t, got.Repositories)
	assert.Equal(t, "copy", got.Repositories[0].Path)

	commitIn(t, copied, "new", "first")
	got, _, err = p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	assert.False(t, got.Proved, "%+v", got)

	_, err = bring(t, p, workBranch)
	require.NoError(t, err)
	got, _, err = p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	assert.True(t, got.Proved, "brought back: %+v", got)
}

func TestUnsaved_AFolderThatCannotBeCheckedIsNotProved(t *testing.T) {
	p, _, copied := cloned(t)
	_, err := p.Stop(t.Context(), "worker", time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "worker", v1alpha1.PhaseStopped)
	// The command that checks does not run.
	p.bubblewrap.helperArgs = append(p.bubblewrap.helperArgs, "no-such-flag")

	got, _, err := p.Unsaved(t.Context(), "worker")

	require.NoError(t, err)
	assert.False(t, got.Proved)
	assert.True(t, got.Unreadable)
	assert.DirExists(t, filepath.Join(copied, ".git"))
}

// stoppedClone is cloned with the worker stopped.
func stoppedClone(t *testing.T) (p *Provider, copied string) {
	t.Helper()
	p, _, copied = cloned(t)
	stop(t, p, "worker")

	return p, copied
}

func stop(t *testing.T, p *Provider, name v1alpha1.Name) {
	t.Helper()
	_, err := p.Stop(t.Context(), name, time.Second)
	require.NoError(t, err)
	waitPhase(t, p, name, v1alpha1.PhaseStopped)
}

func startAndStop(t *testing.T, p *Provider, name v1alpha1.Name) {
	t.Helper()
	_, err := p.Start(t.Context(), name)
	require.NoError(t, err)
	waitPhase(t, p, name, v1alpha1.PhaseRunning)
	stop(t, p, name)
}

func TestDeleteChecked_RemovesOnlyWhatIsStillAsChecked(t *testing.T) {
	p, copied := stoppedClone(t)
	_, seen, err := p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)

	startAndStop(t, p, "worker")
	require.ErrorIs(t, p.DeleteChecked(t.Context(), "worker", seen), ErrChanged)
	require.ErrorIs(t, p.DeleteChecked(t.Context(), "worker", ""), ErrChanged)
	assert.DirExists(t, copied)
	_, err = p.Start(t.Context(), "worker")
	require.NoError(t, err)
	require.ErrorIs(t, p.DeleteChecked(t.Context(), "worker", seen), ErrRunning)
	stop(t, p, "worker")

	_, seen, err = p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	require.NoError(t, p.DeleteChecked(t.Context(), "worker", seen))
	assert.NoDirExists(t, copied)
}

func TestDeleteChecked_ACopyIntoTheFolderChangesIt(t *testing.T) {
	p, copied := stoppedClone(t)
	stop(t, p, "lead")
	_, seen, err := p.Unsaved(t.Context(), "lead")
	require.NoError(t, err)
	commitIn(t, copied, "new", "first")

	_, err = bring(t, p, workBranch)

	require.NoError(t, err)
	require.ErrorIs(t, p.DeleteChecked(t.Context(), "lead", seen), ErrChanged)
}

func TestUnsaved_AStartDuringTheCheckVoidsIt(t *testing.T) {
	p, _ := stoppedClone(t)
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	dir := shortDir(t)
	// The first git of the check waits, in /var/tmp rather than the sandbox's /tmp.
	script := "#!/bin/sh\nsleep 3\nexec " + real + " \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700)) //nolint:gosec // a program
	p.folderPrograms = dir
	done := make(chan error, 1)
	go func() {
		_, _, err := p.Unsaved(t.Context(), "worker")
		done <- err
	}()
	time.Sleep(500 * time.Millisecond)

	startAndStop(t, p, "worker")

	require.ErrorIs(t, <-done, ErrChanged)
}

func TestUnsaved_LooksAtAHomeThatIsApart(t *testing.T) {
	p, _ := stoppedClone(t)
	own := p.layout("worker", false).home
	require.NoError(t, os.MkdirAll(own, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(own, "report.md"), []byte("x"), 0o600))

	got, _, err := p.Unsaved(t.Context(), "worker")

	require.NoError(t, err)
	assert.Equal(t, []string{".home/report.md"}, got.Files)
}

func TestCloneRepository_ForAWorkerThatNeverRan(t *testing.T) {
	p, _, _ := leadAndWorker(t)
	labels := map[string]string{LabelBotName: "new", LabelBotUID: "uid-new"}
	of := Clone{Folder: "repo", Branch: "main", Name: "copy", Labels: labels}
	_, err := p.CloneRepository(t.Context(), p, "lead", "new", Clone{Folder: "repo", Branch: "main", Name: "copy"})
	require.ErrorIs(t, err, v1alpha1.ErrNotFound)

	_, err = p.CloneRepository(t.Context(), p, "lead", "new", of)

	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Delete(t.Context(), "new") })
	folders, err := p.Folders(t.Context())
	require.NoError(t, err)
	assert.Contains(t, folders, Folder{Name: "new", Bot: "new", UID: "uid-new", Path: p.layout("new", false).data})
	got, _, err := p.Unsaved(t.Context(), "new")
	require.NoError(t, err)
	assert.True(t, got.Proved, "%+v", got)
	_, err = p.Start(t.Context(), "new")
	require.ErrorIs(t, err, v1alpha1.ErrNotFound)
	running(t, p, "new", v1alpha1.Spec{Labels: labels})
	assert.DirExists(t, filepath.Join(p.layout("new", false).data, "copy", ".git"))
}

func TestDeleteChecked_RefusesWhatHoldsAMount(t *testing.T) {
	p, home := stoppedClone(t)
	_, seen, err := p.Unsaved(t.Context(), "worker")
	require.NoError(t, err)
	real := mountPoints
	t.Cleanup(func() { mountPoints = real })
	resolved, err := filepath.EvalSymlinks(home)
	require.NoError(t, err)
	mountPoints = func() ([]string, error) { return []string{filepath.Join(resolved, "disk")}, nil }

	require.ErrorIs(t, p.DeleteChecked(t.Context(), "worker", seen), ErrMounted)

	assert.DirExists(t, home)
}
