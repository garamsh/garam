package egress_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A new secret is sealed with egressapi's Secret.Seal, which refuses
// one that does not say where it is put in (sluice ADR 0036). No
// program of the repository seals one past it.
func TestNoSecretIsSealedPastTheCheckOfWhereItIsPutIn(t *testing.T) {
	const root, sealedPackage = "../../..", `"github.com/garamsh/sluice/sealed"`
	var past []string
	read := 0
	require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name != ".." && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		read++
		for _, imported := range file.Imports {
			if imported.Path.Value != sealedPackage {
				continue
			}
			name := "sealed"
			if imported.Name != nil {
				name = imported.Name.Name
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "Seal" {
					if x, ok := s.X.(*ast.Ident); ok && x.Name == name {
						past = append(past, files.Position(s.Pos()).String())
					}
				}
				return true
			})
		}
		return nil
	}))
	require.Greater(t, read, 500, "the repository was read")
	assert.Empty(t, past)
}
