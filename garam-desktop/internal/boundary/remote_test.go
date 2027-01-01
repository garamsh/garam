package boundary_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// What leaves the PC for its owner's other devices is made in package
// remote. It reaches no package that holds a login, a key of a bot's or
// a way to garam or to the daemon, itself or through another
// (ADR-0447, "What keeps a login on its PC").
func TestRemote_ReachesNoLogin(t *testing.T) {
	read(t, "remote")
	got := deps(t, internal+"/remote")
	for _, f := range []string{
		internal + "/secret", internal + "/secretservice", internal + "/claudesettings", internal + "/cloudkey",
		internal + "/egress",
		internal + "/tokenbroker", internal + "/connectors", place, account, bot, wails,
		"github.com/garamsh/garam/lib/session", "os/exec",
	} {
		if d, found := has(got, f); found {
			t.Errorf("remote depends on %s, which it must not (ADR-0447)", d)
		}
	}
}

// The private keys of a PC's remote use are reached from where the app is
// put together, and from nowhere else (ADR-0447 section 1.3).
func TestRemoteKeyring_IsReachedFromWhereTheAppIsMadeAlone(t *testing.T) {
	const keyring = internal + "/remote/keyring"
	root := filepath.Join("..", "..")
	allowed := []string{"internal/remote/keyring", "internal/app/hub.go", "cmd/garam-desktop/remote.go"}
	seen := 0
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, one := range file.Imports {
			if name, _ := strconv.Unquote(one.Path.Value); name != keyring {
				continue
			}
			seen++
			at, err := filepath.Rel(root, path)
			require.NoError(t, err)
			at = filepath.ToSlash(at)
			ok := false
			for _, a := range allowed {
				ok = ok || at == a || strings.HasPrefix(at, a+"/")
			}
			if !ok {
				t.Errorf("%s imports the keyring of the remote keys", at)
			}
		}
		return nil
	}))
	require.NotZero(t, seen, "control: the keyring's own test imports it")
}
