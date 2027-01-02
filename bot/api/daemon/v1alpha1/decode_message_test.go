package v1alpha1_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// A message's body is read whole: every member a client writes is the one the daemon reads.
func TestDecodeNewMessage_ReadsEveryMember(t *testing.T) {
	sent := v1alpha1.NewMessage{
		Content: "hello", Suggest: true, Environment: map[string]string{"A": "b"},
		Files:        []v1alpha1.MessageFile{{Name: "a.txt", Type: "text/plain", Data: []byte("a")}},
		Conversation: "c1", Earlier: "before", SandboxOnly: true,
		ScreenConfirmed: true, GitHubRefused: true,
	}
	for i, v := 0, reflect.ValueOf(sent); i < v.NumField(); i++ {
		require.False(t, v.Field(i).IsZero(), "give %s a value here, and have DecodeNewMessage read it", v.Type().Field(i).Name)
	}
	data, err := json.Marshal(sent)
	require.NoError(t, err)

	got, err := v1alpha1.DecodeNewMessage(data)

	require.NoError(t, err)
	assert.Equal(t, sent, got)
}
