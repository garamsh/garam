package document_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

func TestCopyName_IsAlwaysANameAServerTakes(t *testing.T) {
	titles := map[string]string{
		"":                       "Untitled",
		"  ":                     "Untitled",
		".":                      "Untitled",
		"plan":                   "plan",
		"a/b":                    "a-b",
		". .hidden":              "hidden",
		strings.Repeat("가", 150): strings.Repeat("가", document.MaxNameRunes),
	}
	for title, want := range titles {
		got := document.CopyName(title)
		assert.Equal(t, want, got, "%q", title)
		_, err := document.NodeName(got)
		assert.NoError(t, err, "%q", title)
	}
}
