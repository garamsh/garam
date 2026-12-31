package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Nothing but a running app can ask main whether its runtime is shut,
// so its source is read: the app is built after the call that shuts
// it, and the window is given what that call answers.
func TestMainShutsTheRuntimeBeforeItBuildsTheApp(t *testing.T) {
	files := token.NewFileSet()
	source, err := parser.ParseFile(files, "main.go", nil, 0)
	require.NoError(t, err)
	var calls []string
	ast.Inspect(source, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			var said bytes.Buffer
			require.NoError(t, printer.Fprint(&said, files, call.Fun))
			calls = append(calls, said.String())
		}
		return true
	})
	var order []string
	for _, call := range calls {
		switch call {
		case "fileserve.Shut", "application.New", "handKey":
			order = append(order, call)
		}
	}
	assert.Equal(t, []string{"fileserve.Shut", "application.New", "handKey"}, order)
}

// Nor can main be asked what moves the tasks of the pages: it does so
// once the version is ready, when the keychain opens and when a page is
// brought back.
func TestMainMovesTheTasks(t *testing.T) {
	source, err := os.ReadFile("main.go")
	require.NoError(t, err)

	assert.Equal(t, 1, strings.Count(string(source), "moving.Move(working)"))
	assert.Equal(t, 1, strings.Count(string(source), "moving.Move(ctx))"))
	assert.Equal(t, 1, strings.Count(string(source), "app.WithRestored(pages, moving.Move)"))
}
