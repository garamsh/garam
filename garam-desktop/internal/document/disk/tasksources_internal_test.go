package disk

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/lib/cowork"
)

// One page that reads as no task keeps no other from being given, and a
// canvas's source is no task's words.
func TestTaskSources_LeavesOutOnlyWhatDoesNotRead(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir(), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	for id, kind := range map[string]cowork.PageKind{"bad": cowork.PageKindPage, "good": cowork.PageKindPage, "drawn": cowork.PageKindCanvas} {
		s.pages[id] = page.Page{ID: id, Kind: kind, Title: id, Body: "words", Tasks: json.RawMessage(`{}`)}
	}
	bad := s.pages["bad"]
	bad.Tasks = json.RawMessage(`[1]`)
	s.pages["bad"] = bad

	got, err := s.TaskSources(t.Context())

	require.ErrorContains(t, err, "page bad")
	require.Len(t, got, 2)
	assert.Equal(t, []string{"drawn", "good"}, []string{got[0].ID, got[1].ID})
	assert.Empty(t, got[0].Body)
	assert.Equal(t, "words", got[1].Body)
}
