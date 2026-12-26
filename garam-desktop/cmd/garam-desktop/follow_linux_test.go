package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/handover"
)

// after is a version on its first start in the place of another app,
// whose end of the pair and folder of marks it answers.
func after(t *testing.T) (f follows, before *os.File, marks string) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	require.NoError(t, err)
	before = os.NewFile(uintptr(fds[0]), "before") //nolint:gosec // a descriptor
	t.Cleanup(func() { _ = before.Close() })
	t.Setenv("GARAM_HANDOVER", strconv.Itoa(fds[1]))
	run, marks := watched(t)
	f = follows{Run: run, before: handover.FromEnvironment(func([]string) {})}
	require.NotNil(t, f.before)
	return f, before, marks
}

func TestFollows_IsReadyAndBeginsOnlyOnceTheAppBeforeIsGone(t *testing.T) {
	f, before, marks := after(t)
	require.NoError(t, json.NewEncoder(before).Encode(map[string]any{"view": app.HandedView{Page: "p", Version: "1.1.0"}}))
	assert.Equal(t, &app.HandedView{Page: "p", Version: "1.1.0"}, f.handed())
	begins := f.begins()

	f.Shown()
	var said map[string]bool
	require.NoError(t, json.NewDecoder(before).Decode(&said))
	assert.True(t, said["shown"])
	select {
	case <-begins:
		t.Fatal("two apps would work on the same data")
	case <-time.After(100 * time.Millisecond):
	}
	assert.NoFileExists(t, filepath.Join(marks, "ready"), "the app before may still end it, and the data goes back")

	require.NoError(t, before.Close())
	select {
	case <-begins:
	case <-time.After(5 * time.Second):
		t.Fatal("it does not begin")
	}
	assert.FileExists(t, filepath.Join(marks, "ready"))
}

func TestFollows_AVersionThatWasReadyBeforeWaitsForTheAppBeforeTheSame(t *testing.T) {
	t.Setenv("GARAM_LAUNCH_WAS_READY", "1")
	f, before, _ := after(t)
	<-f.Ready()
	begins := f.begins()
	select {
	case <-begins:
		t.Fatal("two apps would work on the same data")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, before.Close())
	select {
	case <-begins:
	case <-time.After(5 * time.Second):
		t.Fatal("it does not begin")
	}
}

func TestFollows_AnAppAPersonOpenedIsReadyAsItsPageIsShown(t *testing.T) {
	run, marks := watched(t)
	f := follows{Run: run}
	assert.Nil(t, f.handed())
	f.Shown()
	assert.FileExists(t, filepath.Join(marks, "ready"))
	<-f.begins()
}

func TestPlaced(t *testing.T) {
	was := windowOptions()
	assert.Equal(t, was, placed(windowOptions(), nil))
	assert.Equal(t, was, placed(windowOptions(), &app.HandedView{Window: app.WindowView{Width: 10, Height: 10}}), "no window is that small")
	got := placed(windowOptions(), &app.HandedView{Window: app.WindowView{Width: 1400, Height: 900}})
	assert.Equal(t, []int{1400, 900}, []int{got.Width, got.Height})
	got = placed(windowOptions(), &app.HandedView{Window: app.WindowView{Width: 2560, Height: 1400, Maximised: true}})
	assert.Equal(t, application.WindowState(application.WindowStateMaximised), got.StartState)
	assert.Equal(t, was.Width, got.Width)
}
