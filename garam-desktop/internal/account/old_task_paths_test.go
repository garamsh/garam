package account_test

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

// movedAway are the operations that answer 410 once an organization's
// tasks have moved (ADR-0475 decision 22).
var movedAway = []string{
	"CreateCoworkTask", "GetCoworkTask", "ListCoworkPageTasks",
	"MoveCoworkTask", "ListCoworkTaskMoves", "ListCoworkQuestions",
	"AnswerCoworkQuestion", "WithdrawCoworkQuestion", "DeferCoworkTask",
	"ResumeCoworkTask", "AssignTaskToMyBot", "ReleaseTaskFromMyBot",
	"ListMyCoworkTasks", "ListMyDoneCoworkTasks", "ListMyCoworkNotices",
	"ReadMyCoworkNotices", "ListBotCoworkTasks", "ListBotCoworkNotices",
	"ReadBotCoworkNotices", "AddCoworkPageActionItem",
}

func TestDesktop_CallsNoOperationThatMovedTasksAnswerGone(t *testing.T) {
	var called []string
	files := 0
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		files++
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				// The client makes up to four methods of an operation.
				op := strings.TrimSuffix(strings.TrimSuffix(sel.Sel.Name, "WithResponse"), "WithBody")
				if slices.Contains(movedAway, op) {
					called = append(called, path+": "+sel.Sel.Name)
				}
			}
			return true
		})
		return nil
	})

	require.NoError(t, err)
	require.Greater(t, files, 100, "the desktop's sources were not read")
	assert.Empty(t, called)
}
