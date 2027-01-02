package bottool_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
)

// ADR-0451 decisions 13 and 16: the list of who may ask and the owner's
// press are no tool's to reach, in a turn that a press started among
// them. What the tools reach of the messages is named here, so that a
// method added to them is judged against that rule.
func TestTools_ReachNeitherTheAskersNorThePress(t *testing.T) {
	messages := reflect.TypeFor[bottool.Messages]()
	var reached []string
	for i := range messages.NumMethod() {
		reached = append(reached, messages.Method(i).Name)
	}
	assert.ElementsMatch(t, []string{
		"AddWait", "Waits", "CancelWait", "Send", "Inbox", "Exchanged", "MarkRead", "UseTool",
		"OwnersChat", "ReachInTask", "RecordToolUse", "NameWork", "MarkTurn", "TurnMarked",
		"MarkItems", "ItemsMarked", "Origin", "Happened", "Seen", "Changes", "Woken",
		"GivenWork", "AskersOf", "PressedFor",
		// The message of the turn in hand, which a write of GitHub's is judged by.
		"InHandOf",
		// The mark of what a repository's writers wrote, which is put on
		// and read by the reads and writes of GitHub.
		"MarkWriters", "TurnBearing",
		// Whether a fetch or a push may go on.
		"StopAsked",
	}, reached)
}
