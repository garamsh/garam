package app_test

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

// The owner alone turns the stop switch, on the PC's screen (ADR-0450
// decision 23): the page's service is its only caller, so no bot's hub
// tool, webhook or another's message reaches it.
func TestStopSwitch_OnlyThePagesServiceTurnsIt(t *testing.T) {
	var callers []string
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() ||
				!strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if at, ok := n.(*ast.SelectorExpr); ok && at.Sel.Name == "SetStopSwitch" {
					callers = append(callers, filepath.ToSlash(path))
				}
				return true
			})
			return nil
		})
		require.NoError(t, err)
	}
	slices.Sort(callers)

	assert.Equal(t, []string{
		"../../internal/app/stop_switch.go",
		// The core keeps it in its own store.
		"../../internal/message/stop_switch.go",
	}, slices.Compact(callers))
}
