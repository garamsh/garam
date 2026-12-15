package automation

import (
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// prompt is the task a message that woke an automation gives its bot:
// the owner's instruction, which is the task, and after it the message
// quoted as material under a line naming its sender and the mark the
// message server put on it, so nothing the sender wrote reads as the
// owner's instruction (ADR-0320 decision 5, ADR-0321 decision 5).
func prompt(instruction string, m message.Message) string {
	return instruction + "\n\n---\nThe message that woke this automation. From: " + m.Sender +
		" (" + string(m.Standing) + ")\n" + message.Material + "\n\n" + message.Quote(m.Body)
}
