package remote_test

import (
	"encoding/json"
	"testing"

	"github.com/garamsh/garam/lib/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A device that does not know sendWaits reads the item that says it as
// it reads any other.
func TestItem_IsReadByADeviceThatDoesNotKnowSendWaits(t *testing.T) {
	text := "I asked."
	sent, err := json.Marshal(remote.ChatPageData{Chat: "c", Items: []remote.Item{
		{Place: 1, Change: 2, ID: "m", From: "b", At: 3, Text: &text, SendWaits: true},
	}})
	require.NoError(t, err)
	require.Contains(t, string(sent), `"sendWaits":true`, "control")

	var before struct {
		Items []struct {
			Place int64   `json:"place"`
			ID    string  `json:"id"`
			Text  *string `json:"text"`
		} `json:"items"`
	}
	require.NoError(t, remote.Word{Name: remote.SayChatPage, Data: sent}.Read(&before))

	require.Len(t, before.Items, 1)
	assert.Equal(t, int64(1), before.Items[0].Place)
	assert.Equal(t, "m", before.Items[0].ID)
	assert.Equal(t, text, *before.Items[0].Text)
}
