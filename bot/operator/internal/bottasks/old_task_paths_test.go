package bottasks_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The routes that answer 410 once an organization's tasks have moved (garam ADR-0475 decision 22): garam's
// Cowork task, notice and action item routes, and a page's task and question routes.
var (
	movedRoute = regexp.MustCompile(`cowork/(tasks|notices)|action-items|cowork/pages/[^/]+/(tasks?|questions)\b`)
	// What the operator puts below a page's route, which it builds from the ID.
	movedRest = regexp.MustCompile(`^/(tasks?|questions)\b`)
)

func TestOperator_CallsNoRouteThatMovedTasksAnswerGone(t *testing.T) {
	var called []string
	files := 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		files++
		text := func(e ast.Expr) string {
			lit, ok := e.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return ""
			}
			s, err := strconv.Unquote(lit.Value)
			require.NoError(t, err)
			return s
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if s := text(n); movedRoute.MatchString(s) {
					called = append(called, path+": "+s)
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "get" && sel.Sel.Name != "pagePath") {
					return true
				}
				for _, arg := range n.Args {
					if s := text(arg); movedRest.MatchString(s) {
						called = append(called, path+": "+sel.Sel.Name+" "+s)
					}
				}
			}
			return true
		})
		return nil
	})

	require.NoError(t, err)
	require.Greater(t, files, 30, "the operator's sources were not read")
	assert.Empty(t, called)
}
