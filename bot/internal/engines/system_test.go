package engines_test

import (
	"archive/tar"
	"debug/elf"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/garamsh/garam/bot/internal/engines"
)

// TestTheSystemHoldsWhatTheEnginesNeed holds that garam's Linux has every shared library, and the
// loader, that a program of a listed engine names as needed. GARAM_LINUX_SYSTEM is the file system of
// a build of it (packaging/linux-system, which runs this). Every engine is fetched from its maker for
// this machine's architecture, and none of it stays.
func TestTheSystemHoldsWhatTheEnginesNeed(t *testing.T) {
	system := os.Getenv("GARAM_LINUX_SYSTEM")
	if system == "" {
		t.Skip("GARAM_LINUX_SYSTEM names the file system of a build of garam's Linux")
	}
	held := libraries(t, system)
	list, err := engines.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manager := engines.New(engines.Options{Dir: dir, List: list, Arch: runtime.GOARCH, Client: http.DefaultClient})
	for _, e := range list.Engines {
		if err := manager.Install(t.Context(), e.Name, nil); err != nil {
			t.Fatal(err)
		}
	}
	programs := 0
	err = filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		program, err := elf.Open(file)
		var notELF *elf.FormatError
		if errors.As(err, &notELF) || errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		defer func() { _ = program.Close() }()
		programs++
		needed, err := program.ImportedLibraries()
		if err != nil {
			return err
		}
		if loader := program.Section(".interp"); loader != nil {
			name, err := loader.Data()
			if err != nil {
				return err
			}
			needed = append(needed, path.Base(strings.TrimRight(string(name), "\x00")))
		}
		for _, library := range needed {
			if !held[library] {
				t.Errorf("%s needs %s, which the system does not hold", filepath.Base(file), library)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// claude, codex, the program it runs tools in, node and opencode.
	if programs < 5 {
		t.Errorf("only %d programs were read", programs)
	}
}

// libraries are the names the loader can find in the file system of the archive at file.
func libraries(t *testing.T, file string) map[string]bool {
	t.Helper()
	compressed, err := os.Open(file) //nolint:gosec // the test's own input
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = compressed.Close() }()
	plain, err := zstd.NewReader(compressed)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	folders := map[string]bool{"usr/lib": true, "usr/lib/x86_64-linux-gnu": true, "usr/lib/aarch64-linux-gnu": true, "usr/lib64": true}
	held := map[string]bool{}
	for archive := tar.NewReader(plain); ; {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return held
		}
		if err != nil {
			t.Fatal(err)
		}
		name := path.Clean(header.Name)
		if header.Typeflag != tar.TypeDir && folders[path.Dir(name)] {
			held[path.Base(name)] = true
		}
	}
}
