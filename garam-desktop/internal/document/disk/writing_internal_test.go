package disk

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
)

func TestWriting_OfAFormatThisBuildDoesNotKnowIsLeftAlone(t *testing.T) {
	s, err := Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	u := s.Unsent()
	later := writingRecord{Page: "p", At: time.Now().UnixMilli(), Format: writingFormat + 1}
	require.NoError(t, u.writeWriting(ownWritingBlob, writings{Records: map[string]writingRecord{"/r": later}}))

	found, err := u.Writings("", "", "p")
	require.NoError(t, err)
	assert.Empty(t, found)
	require.NoError(t, u.KeepFor("alice"))
	left, err := u.readWriting(ownWritingBlob)
	require.NoError(t, err)
	assert.Contains(t, left.Records, "/r")
}
