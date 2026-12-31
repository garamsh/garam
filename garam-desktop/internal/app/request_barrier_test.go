package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page words a RequestBarrier by its type, so a reason the core adds
// reaches it only once the type lists it.
func TestRequestBarrier_ListsEveryReasonTheCoreGives(t *testing.T) {
	listed := map[string]bool{}
	for _, name := range reasonsIn(t, "automation.go", "Barrier") {
		listed[name] = true
	}
	for _, file := range []struct{ path, pkg string }{
		{"../automation/inbound.go", "automation"},
		{"../errand/errand.go", "errand"},
	} {
		names := reasonsIn(t, file.path, "Reason")
		require.NotEmpty(t, names, file.path)
		for _, name := range names {
			// A model the key does not allow is a status, not this.
			if name == "Model" {
				continue
			}
			// ReasonUnanswered is listed by the engine's name for it.
			if name == "Unanswered" {
				name = "EngineUnanswered"
			}
			assert.True(t, listed[name], "%s.Reason%s is no RequestBarrier", file.pkg, name)
		}
	}
}

// reasonsIn answers the names of the constants path declares under
// prefix, without the prefix.
func reasonsIn(t *testing.T, path, prefix string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	require.NoError(t, err, strconv.Quote(path))
	var names []string
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			for _, id := range spec.(*ast.ValueSpec).Names {
				if name, ok := strings.CutPrefix(id.Name, prefix); ok && name != "" {
					names = append(names, name)
				}
			}
		}
	}
	return names
}
