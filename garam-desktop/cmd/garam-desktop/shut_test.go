package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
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
