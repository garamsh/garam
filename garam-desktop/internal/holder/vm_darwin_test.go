//go:build cgo

package holder

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// specOf is a machine of files that hold nothing.
func specOf(t *testing.T) Spec {
	t.Helper()
	dir := t.TempDir()
	file := func(name string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		require.NoError(t, os.Truncate(path, mebibyte))
		return path
	}
	console, err := os.Create(filepath.Join(dir, "console")) //nolint:gosec // the test's own
	require.NoError(t, err)
	t.Cleanup(func() { _ = console.Close() })
	return Spec{
		Kernel: file("vmlinuz"), Initrd: file("initrd.img"), System: file("system.img"), Work: file("work.img"), Logins: file("logins.img"),
		Memory: MemoryOf(4 << 30), CPUs: 2, Console: console,
	}
}

// macOS answers for a program that carries the entitlement alone, so
// tooling/ci/desktop-os.sh signs this test with it and says so.
func TestNewVM_IsOneThatMacOSTakes(t *testing.T) {
	if os.Getenv("GARAM_TEST_ENTITLED") == "" {
		t.Skip("this program does not carry com.apple.security.virtualization")
	}
	m, err := NewVM(specOf(t))
	require.NoError(t, err)
	select {
	case <-m.Done():
		assert.Fail(t, "a machine that nobody started is over")
	default:
	}
}

func TestNewVM_NamesWhatIsNotThere(t *testing.T) {
	for name, without := range map[string]func(*Spec, string){
		"the kernel": func(s *Spec, no string) { s.Kernel = no },
		"the system": func(s *Spec, no string) { s.System = no },
		"the work":   func(s *Spec, no string) { s.Work = no },
		"the logins": func(s *Spec, no string) { s.Logins = no },
	} {
		t.Run(name, func(t *testing.T) {
			s := specOf(t)
			without(&s, filepath.Join(t.TempDir(), "nothing"))
			_, err := NewVM(s)
			require.Error(t, err)
		})
	}
}
