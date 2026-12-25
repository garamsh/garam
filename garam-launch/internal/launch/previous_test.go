package launch_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/launch"
)

func TestPrunePrevious(t *testing.T) {
	t.Run("the same version again changes nothing", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.install("1.1.0")
		p.install("1.1.0")
		assert.Equal(t, []string{"1.0.0"}, names(t, p.places.Previous))
	})
	t.Run("what either part passed with stays", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.Daemon).pass()
		p.install("1.1.0")
		p.start(launch.App).pass()
		require.NoError(t, p.launcher().Settle())
		p.install("1.2.0")
		p.install("1.3.0")
		assert.Equal(t, []string{"1.0.0", "1.1.0", "1.2.0"}, names(t, p.places.Previous))
	})
	t.Run("of one person's marks for a part the last one counts", func(t *testing.T) {
		p := newPC(t)
		for i, v := range []string{"1.0.0", "1.1.0"} {
			path := filepath.Join(p.places.Passed, "garam-desktop_"+v+"_1")
			require.NoError(t, os.WriteFile(path, nil, 0o600))
			made := p.now.Add(-time.Duration(i) * time.Hour)
			require.NoError(t, os.Chtimes(path, made, made))
		}
		for _, name := range []string{"garam-desktop_1.2.0", "garam-desktop_.._1", "other_1.2.0_1", "1.2.0"} {
			require.NoError(t, os.WriteFile(filepath.Join(p.places.Passed, name), nil, 0o600))
		}
		for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"} {
			p.install(v)
		}
		assert.Equal(t, []string{"1.0.0", "1.3.0"}, names(t, p.places.Previous))
	})
	t.Run("the mark of an account that is gone keeps nothing and goes", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		require.NoError(t, p.launcher().Settle())
		p.install("1.1.0")
		p.install("1.2.0")
		require.Equal(t, []string{"1.0.0", "1.1.0"}, names(t, p.places.Previous))
		p.gone = map[int]bool{os.Getuid(): true}
		p.install("1.3.0")
		assert.Equal(t, []string{".missing", "1.0.0", "1.2.0"}, names(t, p.places.Previous), "a server of accounts may not have answered")
		p.install("1.3.0")
		assert.Contains(t, names(t, p.places.Previous), "1.0.0", "the same package again is no other")
		p.gone = nil
		p.install("1.4.0")
		assert.Equal(t, []string{"1.0.0", "1.3.0"}, names(t, p.places.Previous))
		p.gone = map[int]bool{os.Getuid(): true}
		p.install("1.5.0")
		assert.Contains(t, names(t, p.places.Previous), "1.0.0", "it was found between")
		p.install("1.6.0")
		assert.Equal(t, []string{".missing", "1.5.0"}, names(t, p.places.Previous))
		assert.Empty(t, names(t, p.places.Passed))
	})
	t.Run("folders count as no name, and one that holds something stays", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.install("1.1.0")
		for i := range 10_005 {
			require.NoError(t, os.Mkdir(filepath.Join(p.places.Passed, fmt.Sprintf("%d", i)), 0o700))
		}
		require.NoError(t, os.WriteFile(filepath.Join(p.places.Passed, "7", "of someone"), nil, 0o600))
		p.install("1.2.0")
		assert.Equal(t, []string{"1.1.0"}, names(t, p.places.Previous))
		assert.Equal(t, []string{"7"}, names(t, p.places.Passed))
	})
	t.Run("where not every mark can be read every version stays, and less is there the next time", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.install("1.1.0")
		for i := range 10_005 {
			require.NoError(t, os.WriteFile(filepath.Join(p.places.Passed, fmt.Sprintf("junk %d", i)), nil, 0o600))
		}
		p.install("1.2.0")
		assert.Equal(t, []string{"1.0.0", "1.1.0"}, names(t, p.places.Previous), "one of the names unread may be of 1.0.0")
		assert.Len(t, names(t, p.places.Passed), 5)
		p.install("1.3.0")
		assert.Equal(t, []string{"1.2.0"}, names(t, p.places.Previous))
		assert.Empty(t, names(t, p.places.Passed))
	})
	t.Run("a start reads none of the others' marks and puts back one that is gone", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.start(launch.App).quit(time.Minute)
		left := names(t, p.places.Passed)
		require.Len(t, left, 1)
		p.start(launch.App).quit(time.Minute)
		assert.Equal(t, left, names(t, p.places.Passed), "one that says it already stays")
		require.NoError(t, os.RemoveAll(p.places.Passed))
		// A folder that can be written and not listed.
		require.NoError(t, os.Mkdir(p.places.Passed, 0o300))
		t.Cleanup(func() { _ = os.Chmod(p.places.Passed, 0o700) }) //nolint:gosec // a folder of the test's
		p.start(launch.App).quit(time.Minute)
		p.start(launch.App).quit(time.Minute)
		require.NoError(t, os.Chmod(p.places.Passed, 0o700)) //nolint:gosec // a folder of the test's
		assert.Len(t, names(t, p.places.Passed), 1)
	})
	t.Run("one mark is left of a person, and none of a part that passed nothing", func(t *testing.T) {
		p := newPC(t)
		p.install("1.0.0")
		p.start(launch.App).pass()
		p.press(launch.App, "1.1.0")
		p.start(launch.App).pass()
		p.start(launch.App).quit(time.Minute)
		marks := names(t, p.places.Passed)
		require.Len(t, marks, 1)
		assert.Regexp(t, `^garam-desktop_1\.1\.0_\d+$`, marks[0])
	})
}
