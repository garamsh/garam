package account_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

func TestSharedWithMe_ReadsWhichPageAnOrganizationsShareNames(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/cowork/shared": repliesWith(map[string]any{"pages": []map[string]any{
			{"share": "s-1", "kind": "node", "org": "acme", "node": "n-1", "name": "Plan", "ownerName": "Ann", "changedAt": added},
			{"share": "s-2", "kind": "copy", "name": "Notes", "ownerName": "Ben", "changedAt": added},
		}}),
	})

	got, err := c.SharedWithMe(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []document.SharedPage{
		{Share: "s-1", Kind: document.SharedNode, Org: "acme", Node: "n-1", Name: "Plan", OwnerName: "Ann", ChangedAt: added},
		{Share: "s-2", Kind: document.SharedCopyOf, Name: "Notes", OwnerName: "Ben", ChangedAt: added},
	}, got)
}

func TestExportSharedPage_NamesTheFileAsTheServerDoes(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/cowork/shared/s-1/export": func(w http.ResponseWriter) {
			w.Header().Set("Content-Disposition", `attachment; filename="Plan.html"`)
			_, _ = w.Write([]byte("<p>Plan</p>"))
		},
	})

	got, err := c.ExportSharedPage(t.Context(), "s-1", document.ExportHTML)

	require.NoError(t, err)
	assert.Equal(t, document.ExportFile{Name: "Plan.html", MediaType: "text/html", Content: "<p>Plan</p>"}, got)
}

func TestSharedPage_SaysAShareThatIsGoneIsNotFound(t *testing.T) {
	c := signedInTo(t, map[string]func(http.ResponseWriter){
		"GET /v1/me/cowork/shared/s-1": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"no such share"}`))
		},
	})

	_, err := c.SharedPage(t.Context(), "s-1")

	assert.True(t, errorx.IsKind(err, errorx.KindNotFound))
}

func TestChangeSharedPage_SaysWhyAnEditIsRefused(t *testing.T) {
	for status, kind := range map[int]errorx.Kind{
		http.StatusForbidden: errorx.KindPermissionDenied,
		http.StatusConflict:  errorx.KindFailedPrecondition,
	} {
		c := signedInTo(t, map[string]func(http.ResponseWriter){
			"PATCH /v1/me/cowork/shared/s-1": func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"detail":"no"}`))
			},
		})

		_, err := c.ChangeSharedPage(t.Context(), "s-1", "new", 3)

		assert.True(t, errorx.IsKind(err, kind), "%d: %v", status, err)
	}
}
