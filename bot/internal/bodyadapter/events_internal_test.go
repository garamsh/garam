package bodyadapter

import (
	"testing"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
	textv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/text/v1alpha1"
	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// The fake brain says no report, so the events are handed to turn as the core would write them.
func TestTurnTake_MarksAReportAsANoticeAndNoAnswer(t *testing.T) {
	for purpose, notice := range map[textv1.Purpose]bool{
		textv1.Purpose_PURPOSE_UNSPECIFIED: false,
		textv1.Purpose_PURPOSE_ANSWER:      false,
		textv1.Purpose_PURPOSE_REPORT:      true,
	} {
		var said []v1alpha1.Event
		turn := &turn{number: 1, calls: map[string]string{}}

		turn.take(&bodyv1.Event{Data: &bodyv1.Event_Said{Said: &bodyv1.Said{
			Say: &textv1.Say{Text: "text", Purpose: purpose, Answers: []uint64{1}},
		}}}, func(e v1alpha1.Event) { said = append(said, e) })

		assert.Equal(t, []v1alpha1.Event{{Type: v1alpha1.EventMessage, Text: "text", Notice: notice}}, said, purpose.String())
	}
}
