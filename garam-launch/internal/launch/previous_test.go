package launch_test

import (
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
