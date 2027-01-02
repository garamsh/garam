package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// A cluster bot's card keeps its situation, its suggestion and several
// answers.
func TestChatCard_KeepsWhatAQuestionHolds(t *testing.T) {
	context, yes, picks := "The order leaves at noon.", true, []string{"0", "1"}
	got := chatCard(platformsdk.ChatCard{
		Context: &context, Multiple: &yes,
		Choices: []platformsdk.ChatCardChoice{{Const: "0", Title: "tea", Recommended: &yes}},
		Answer:  &platformsdk.ChatCardAnswer{Action: "accept", Picks: &picks},
	})

	assert.Equal(t, context, got.Context)
	assert.True(t, got.Multiple)
	require.Len(t, got.Choices, 1)
	assert.True(t, got.Choices[0].Recommended)
	require.NotNil(t, got.Answer)
	assert.Equal(t, picks, got.Answer.Picks)
}
