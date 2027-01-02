package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	boundEnum   = regexp.MustCompile(`(?ms)^export enum (\w+) \{$(.*?)^\};?$`)
	boundMember = regexp.MustCompile(`(?m)^    (\w+) = `)
)

// The generator writes an enum's constants in the order the files that
// hold them were parsed, and files are parsed at once: one spread over
// two files makes check-gen fail now and then for a change that did not
// touch it.
func TestBound_AnEnumsConstantsStandInOneFile(t *testing.T) {
	root := filepath.Join("..", "..", "frontend", "bindings", "github.com", "garamsh", "garam")
	enums := 0
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Name() != "models.ts" {
			return err
		}
		pkg, err := filepath.Rel(root, filepath.Dir(path))
		require.NoError(t, err)
		written, err := os.ReadFile(path)
		require.NoError(t, err)
		found := boundEnum.FindAllStringSubmatch(string(written), -1)
		if len(found) == 0 {
			return nil
		}
		declared := constantFiles(t, filepath.Join("..", "..", "..", pkg))
		for _, enum := range found {
			enums++
			files := map[string]bool{}
			for _, member := range boundMember.FindAllStringSubmatch(enum[2], -1) {
				file, ok := declared[member[1]]
				require.True(t, ok, "%s.%s.%s is no constant of the package", pkg, enum[1], member[1])
				files[file] = true
			}
			assert.Len(t, files, 1, "the constants of %s.%s", pkg, enum[1])
		}
		return nil
	}))
	require.NotZero(t, enums)
}

// constantFiles is the file of each constant a package declares.
func constantFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	require.NoError(t, err)
	files := map[string]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				for _, name := range spec.(*ast.ValueSpec).Names {
					files[name.Name] = filepath.Base(path)
				}
			}
		}
	}
	return files
}
