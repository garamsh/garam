//go:build linux

package handover_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/handover"
)

// The test's own program is the launcher and the app it starts.
func TestMain(m *testing.M) {
	if is := os.Getenv("NEXT_APP"); is != "" {
		next(is)
		return
	}
	os.Exit(m.Run())
}

// short is a limit that a launcher which copies much is over.
const short = time.Second

// begins is the launcher's word that it becomes the app.
func begins() {
	fd, err := strconv.Atoi(os.Getenv("GARAM_HANDOVER"))
	if err == nil {
		_, err = syscall.Write(fd, []byte(`{"begins":true}`+"\n"))
	}
	if err != nil {
		panic(err)
	}
}

// next is an app that was started to follow another. It writes to the
// file of its name what it was given.
func next(is string) {
	found, undoes := os.Getenv("GARAM_HANDOVER"), os.Getenv("GARAM_HANDOVER_UNDOES")
	var launched []string
	switch is {
	case "copies long":
		time.Sleep(2 * short)
		begins()
		is = "shows"
	case "hangs":
		begins()
	}
	before := handover.FromEnvironment(func(args []string) { launched = append(launched, args...) })
	kept := os.Getenv("GARAM_HANDOVER") + os.Getenv("GARAM_HANDOVER_UNDOES")
	view := before.View(context.Background())
	switch is {
	case "ends":
		return
	case "hangs":
		select {}
	}
	if err := before.Shown(); err != nil {
		panic(err)
	}
	<-before.Gone()
	said, _ := json.Marshal(map[string]any{
		"args": os.Args, "found": found, "undoes": undoes, "kept": kept, "view": len(view), "launched": launched,
		"again": string(before.View(context.Background())),
	})
	if err := os.WriteFile(os.Getenv("NEXT_FILE")+".tmp", said, 0o600); err != nil {
		panic(err)
	}
	_ = os.Rename(os.Getenv("NEXT_FILE")+".tmp", os.Getenv("NEXT_FILE"))
}

// before is the app before, in a process of its own: what it holds is
// let go of as it ends.
func TestTheAppBefore(t *testing.T) {
	if os.Getenv("NEXT_FILE") == "" || os.Getenv("NEXT_ROLE") == "" {
		t.Skip("run by the test below")
	}
	require.NoError(t, os.Setenv("NEXT_APP", "shows"))
	view, err := json.Marshal(strings.Repeat("typed ", 1<<20))
	require.NoError(t, err)
	n, err := handover.Start(os.Args[0], view, "1.2.0")
	require.NoError(t, err)
	n.Launched([]string{"garam-desktop", "garam://inbox/seat/a/b"})
	require.NoError(t, n.Shown(time.Minute))
	fmt.Println("shown")
}

func TestStart_GivesTheViewAndEndsOnlyAfterTheNewOneIsShown(t *testing.T) {
	file := filepath.Join(t.TempDir(), "said")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run", "TestTheAppBefore$", "-test.v")
	cmd.Env = append(os.Environ(), "NEXT_FILE="+file, "NEXT_ROLE=before")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
	require.Contains(t, string(out), "shown")
	var said map[string]any
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(file) //nolint:gosec // the test's
		return err == nil && json.Unmarshal(raw, &said) == nil
	}, 10*time.Second, 10*time.Millisecond, "the new one goes on once the one before is gone")
	assert.Equal(t, map[string]any{
		"args": []any{"garam-desktop"}, "found": "3", "undoes": "1.2.0", "kept": "", "view": float64(6<<20 + 2),
		"launched": []any{"garam-desktop", "garam://inbox/seat/a/b"}, "again": "",
	}, said)
}

func TestShown_EndsAnAppThatDoesNotShowItself(t *testing.T) {
	for is, limit := range map[string]time.Duration{"ends": time.Minute, "hangs": short} {
		t.Run(is, func(t *testing.T) {
			t.Setenv("NEXT_APP", is)
			began := time.Now()
			n, err := handover.Start(os.Args[0], handover.View(`{}`), "")
			require.NoError(t, err)
			require.ErrorIs(t, n.Shown(limit), handover.ErrNotShown)
			assert.Less(t, time.Since(began), 20*time.Second)
			_, err = os.Stat(fmt.Sprintf("/proc/%d", handover.Pid(n)))
			assert.ErrorIs(t, err, os.ErrNotExist, "it is ended and waited for")
		})
	}
}

func TestStart_ANewAppIsNotLeftWaitingForAPageThatGaveNoView(t *testing.T) {
	t.Setenv("NEXT_APP", "shows")
	t.Setenv("NEXT_FILE", filepath.Join(t.TempDir(), "said"))
	n, err := handover.Start(os.Args[0], nil, "")
	require.NoError(t, err)
	require.NoError(t, n.Shown(20*time.Second))
}

func TestShown_TheCopyOfTheDataCountsForNothing(t *testing.T) {
	t.Setenv("NEXT_APP", "copies long")
	t.Setenv("NEXT_FILE", filepath.Join(t.TempDir(), "said"))
	n, err := handover.Start(os.Args[0], nil, "")
	require.NoError(t, err)
	require.NoError(t, n.Shown(short))
	select {
	case <-n.Begun():
	default:
		t.Error("an app that was shown is not said to have begun")
	}
}

func TestStart_WithNoLauncher(t *testing.T) {
	_, err := handover.Start("/no/such/launcher", nil, "")
	require.Error(t, err)
}

func TestFromEnvironment_IsNoneWhereAPersonOpenedTheApp(t *testing.T) {
	assert.Nil(t, handover.FromEnvironment(nil))
	t.Setenv("GARAM_HANDOVER", "987654")
	assert.Nil(t, handover.FromEnvironment(nil), "it names nothing that is open")
	assert.Empty(t, os.Getenv("GARAM_HANDOVER"))
}
