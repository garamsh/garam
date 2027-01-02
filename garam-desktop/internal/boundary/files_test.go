package boundary_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writesInto are the functions of os that can write into a file that is
// there already. os.CreateTemp makes a new one.
var writesInto = []string{"Create", "OpenFile", "Truncate", "WriteFile"}

// writersInto are the calls of them outside the tests, and why none
// writes into a file of the app's folder that has content.
var writersInto = map[string]string{
	"internal/store/store.go OpenFile":                                        "makes the database, which is copied whole",
	"internal/linuxsetup/files.go WriteFile":                                  "makes a mark, which stays empty",
	"internal/linuxsetup/login.go WriteFile":                                  "makes a mark, which stays empty",
	"internal/participant/sqlite/sqlite.go OpenFile":                          "opens a lock, which stays empty",
	"internal/automation/filestore/filestore.go OpenFile":                     "opens a lock, which stays empty",
	"internal/app/sign_out_unfinished.go WriteFile":                           "makes a mark, which stays empty",
	"internal/automation/convert.go WriteFile":                                "makes a mark, which stays empty",
	"internal/app/documents_moved.go WriteFile":                               "makes a mark, which stays empty",
	"internal/document/page/lock.go OpenFile":                                 "opens a lock, which stays empty",
	"internal/bridge/lock_unix.go OpenFile":                                   "opens a lock in the bridge's folder, which the launcher does not copy",
	"internal/bridge/lock_windows.go OpenFile":                                "opens a lock in the bridge's folder, which the launcher does not copy",
	"internal/bridge/lock_other.go OpenFile":                                  "opens a lock in the bridge's folder, which the launcher does not copy",
	"internal/holder/log.go OpenFile":                                         "goes on with the holder's log, which the launcher does not copy",
	"internal/holder/distributed.go OpenFile":                                 "makes the file of the holder's lock, which stays as it is",
	"internal/holder/distributed.go WriteFile":                                "makes a mark, which stays empty",
	"internal/holder/disk.go OpenFile":                                        "lengthens a disk of garam's Linux, on a Mac, which has no launcher",
	"internal/holder/program.go WriteFile":                                    "makes a mark, which stays empty",
	"internal/document/disk/adopt.go WriteFile":                               "makes a mark, which stays empty",
	"internal/app/personal_bot.go WriteFile":                                  "writes a file beside the one it then replaces",
	"internal/app/cowork_files.go OpenFile":                                   "makes a file the person saves outside the folder, and only a new one",
	"internal/app/skillfile_unix.go OpenFile":                                 "reads the file the person picked",
	"internal/app/daemon.go WriteFile":                                        "writes into the daemon's folder of before",
	"internal/holder/why.go WriteFile":                                        "writes into the folder of garam's Linux, which the launcher does not copy",
	"internal/instance/instance.go OpenFile":                                  "opens a lock, which stays empty",
	"internal/launched/launched.go OpenFile":                                  "makes a mark in the launcher's folder",
	"internal/update/disk_unix.go OpenFile":                                   "opens a lock in the folder of versions, which stays empty",
	"internal/update/linuxsystem.go OpenFile":                                 "makes a copy of a kernel, which it then removes the name of",
	"internal/update/disk_windows.go OpenFile":                                "opens a lock in the folder of versions, which stays empty",
	"internal/update/download.go OpenFile":                                    "goes on with a download in the folder of versions, from where it was cut short",
	"internal/update/package.go OpenFile":                                     "makes a file in the folder of versions, which it then renames",
	"internal/egress/generation.go WriteFile":                                 "writes into the gateway's folder, which the launcher does not copy",
	"internal/egress/egress.go WriteFile":                                     "writes into the gateway's folder, which the launcher does not copy",
	"internal/egress/runner.go WriteFile":                                     "writes into the gateway's folder, which the launcher does not copy",
	"internal/update/unpack.go OpenFile":                                      "makes a file in the folder of versions, and only a new one",
	"internal/secretservice/secretservicetest/secretservicetest.go WriteFile": "is a test's",
}

// The launcher copies the app's folder before a new version's first
// start as hard links of its files, but for the database, and puts the
// copy back when the version fails (ADR-0395). A file written in its
// place would change the copy as well.
func TestFiles_AreReplacedAndNeverWrittenInto(t *testing.T) {
	found := map[string]bool{}
	for _, root := range []string{"../../internal", "../../cmd"} {
		require.NoError(t, filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && slices.Contains(writesInto, s.Sel.Name) {
					if x, ok := s.X.(*ast.Ident); ok && x.Name == "os" {
						found[filepath.ToSlash(strings.TrimPrefix(path, "../../"))+" "+s.Sel.Name] = true
					}
				}
				return true
			})
			return nil
		}))
	}
	for call := range found {
		assert.Contains(t, writersInto, call, "write a new file and rename it over the old one, or say above why this writes into none")
	}
	for call := range writersInto {
		assert.True(t, found[call], "%s is there no more", call)
	}
}
