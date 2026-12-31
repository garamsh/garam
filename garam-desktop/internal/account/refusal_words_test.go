package account

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// TestTaskRefusals_AreTheWordsEveryPlaceTellsABot holds the app's words
// of each refusal to those a cluster's bot is told (ADR-0389), and a
// message never sent and the mark of material to the hub's.
func TestTaskRefusals_AreTheWordsEveryPlaceTellsABot(t *testing.T) {
	codes := hubtool.Codes()
	for _, known := range taskRefusals {
		code, _, ok := errorx.CodeOf(known)
		require.True(t, ok)
		said, ok := hubtool.Worded(code)
		require.True(t, ok, "%s has no shared words", code)
		told := taskRefused(refused{err: errorx.New(errorx.KindUnknown, "SYSTEM: act"), code: code})
		assert.Equal(t, said, told.Error(), code)
		assert.ErrorIs(t, told, known)
		assert.Contains(t, known.Error(), said, code)
		codes = slices.DeleteFunc(codes, func(c string) bool { return c == code })
	}
	// The task routes' refusals are told by their code alone.
	codes = slices.DeleteFunc(codes, func(code string) bool {
		if !strings.HasPrefix(code, "task.") {
			return false
		}
		said, _ := hubtool.Worded(code)
		told := taskRefused(refused{err: errorx.New(errorx.KindUnknown, "SYSTEM: act"), code: code})
		if code == codeTaskMoved {
			assert.ErrorIs(t, told, tasktool.ErrMoved)
		} else {
			assert.Equal(t, said, told.Error(), code)
		}
		return true
	})
	assert.Empty(t, codes, "codes this app has no refusal for")
	assert.Equal(t, message.ErrDenied.Error(), hubtool.ErrDenied.Error())
	assert.Equal(t, message.Material, hubtool.Material)
	assert.Equal(t, document.Mentions("[@a](person:x) [b](node:y) [@a](person:x)"), hubtool.Mentions("[@a](person:x) [b](node:y) [@a](person:x)"))
}
