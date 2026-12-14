package document_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// TestLinkTo_WritesALinkWhoseTextCannotEndEarly holds ADR-0298's link: a
// node's name is the text and `(node:<id>)` the target, and what would
// end the text or the line is left out of the name.
func TestLinkTo_WritesALinkWhoseTextCannotEndEarly(t *testing.T) {
	assert.Equal(t, "[Deploy recovery](node:n1)", document.LinkTo("Deploy recovery", "n1"))
	assert.Equal(t, "[a b c](node:n2)", document.LinkTo("[a]\nb c", "n2"))
	assert.Equal(t, "(node:n1)", document.LinkTarget("n1"))
	assert.Equal(t, "- [ ] [Check the copy](node:n3)", document.ActionItemLine(document.Node{ID: "n3", Name: "Check the copy"}))
}
