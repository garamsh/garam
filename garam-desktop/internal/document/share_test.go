package document_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

func TestExport_MarkdownAndHTMLThatRunsNothing(t *testing.T) {
	body := "## Steps\n\n<script>alert(1)</script>\n"
	md, err := document.Export("Plan: v2", body, document.ExportMarkdown)
	require.NoError(t, err)
	assert.Equal(t, "Plan- v2.md", md.Name)
	assert.True(t, strings.HasPrefix(md.Content, "# Plan: v2\n\n## Steps"))
	page, err := document.Export("Plan", body, document.ExportHTML)
	require.NoError(t, err)
	assert.Equal(t, "Plan.html", page.Name)
	assert.Contains(t, page.Content, "<h2")
	assert.NotContains(t, page.Content, "<script")
	_, err = document.Export("Plan", body, "pdf")
	assert.ErrorIs(t, err, document.ErrExportFormat)
}

func TestMergeShared_KeepsBothSidesUnlessTheyClash(t *testing.T) {
	base := "a\nb\nc\n"
	got, ok := document.MergeShared(base, "a\nb\nc\nd\n", "A\nb\nc\n")
	assert.True(t, ok)
	assert.Equal(t, "A\nb\nc\nd\n", got)
	got, ok = document.MergeShared(base, base, "x\n")
	assert.True(t, ok)
	assert.Equal(t, "x\n", got, "an untouched page takes the recipient's text")
	_, ok = document.MergeShared(base, "a\nB1\nc\n", "a\nB2\nc\n")
	assert.False(t, ok)
}
