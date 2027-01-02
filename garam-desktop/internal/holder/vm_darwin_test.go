//go:build cgo

package holder

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/Code-Hex/vz/v4"
	"github.com/ebitengine/purego/objc"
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
	console, err := NewConsole()
	require.NoError(t, err)
	t.Cleanup(func() { _ = console.Close() })
	return Spec{
		Kernel: file("vmlinuz"), Initrd: file("initrd.img"), System: file("system.img"), Programs: file("programs.img"), Work: file("work.img"), Logins: file("logins.img"),
		Memory: MemoryOf(4 << 30), CPUs: 2, Console: console,
	}
}

// macOS answers for a program that carries the entitlement alone, so
// tooling/ci/desktop-os.sh signs this test with it and says so. A Mac that is
// a virtual machine itself, as a runner of Apple silicon is, makes none.
func TestNewVM_IsOneThatMacOSTakes(t *testing.T) {
	if os.Getenv("GARAM_TEST_ENTITLED") == "" {
		t.Skip("this program does not carry com.apple.security.virtualization")
	}
	if !objc.Send[bool](objc.ID(objc.GetClass("VZVirtualMachine")), objc.RegisterName("isSupported")) {
		t.Skip("this Mac makes no virtual machines")
	}
	m, err := NewVM(specOf(t))
	require.NoError(t, err)
	select {
	case <-m.Done():
		assert.Fail(t, "a machine that nobody started is over")
	default:
	}
}

// The configuration is read back from macOS, since vz does not say it.
func TestConfigure_IsNoMoreThanTheLinuxNeeds(t *testing.T) {
	c, err := configure(specOf(t))
	require.NoError(t, err)
	made := objc.ID(reflect.ValueOf(c).Elem().FieldByName("pointer").Elem().FieldByName("managed").Elem().
		FieldByName("reference").Elem().FieldByName("pointer").Pointer())
	all := func(kind string) []objc.ID {
		devices := made.Send(objc.RegisterName(kind))
		ids := make([]objc.ID, objc.Send[uint](devices, objc.RegisterName("count")))
		for i := range ids {
			ids[i] = devices.Send(objc.RegisterName("objectAtIndex:"), uint(i)) //nolint:gosec // an index
		}
		return ids
	}
	for kind, want := range map[string]int{
		"storageDevices": 4, "networkDevices": 1, "socketDevices": 1, "entropyDevices": 1, "memoryBalloonDevices": 1, "serialPorts": 1,
		"directorySharingDevices": 0, "graphicsDevices": 0, "keyboards": 0, "pointingDevices": 0, "audioDevices": 0, "consoleDevices": 0,
	} {
		assert.Len(t, all(kind), want, kind)
	}
	for i, disk := range all("storageDevices") {
		image := disk.Send(objc.RegisterName("attachment"))
		assert.Equal(t, int(vz.DiskImageCachingModeCached), objc.Send[int](image, objc.RegisterName("cachingMode")), "uncached reads can give the Linux wrong bytes")
		assert.Equal(t, int(vz.DiskImageSynchronizationModeFull), objc.Send[int](image, objc.RegisterName("synchronizationMode")))
		assert.Equal(t, i < 2, objc.Send[bool](image, objc.RegisterName("isReadOnly")), "the system and the programs are not written")
	}
	runtime.KeepAlive(c)
}

func TestNewVM_NamesWhatIsNotThere(t *testing.T) {
	for name, without := range map[string]func(*Spec, string){
		"the kernel":   func(s *Spec, no string) { s.Kernel = no },
		"the system":   func(s *Spec, no string) { s.System = no },
		"the programs": func(s *Spec, no string) { s.Programs = no },
		"the work":     func(s *Spec, no string) { s.Work = no },
		"the logins":   func(s *Spec, no string) { s.Logins = no },
	} {
		t.Run(name, func(t *testing.T) {
			s := specOf(t)
			without(&s, filepath.Join(t.TempDir(), "nothing"))
			_, err := NewVM(s)
			require.Error(t, err)
		})
	}
}
