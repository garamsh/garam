package ask

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/garamsh/garam/bot/api/hubtool"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/card"
)

// note is garam's line to the bot on the answer to r. What the bot
// wrote is quoted as its own words.
// limit bounds what of a service's answer a call's line carries.
func note(r Row, e effect, limit int) string {
	a := r.Answer
	fact := func(name string) string {
		for _, f := range r.Facts {
			if f.Name == name {
				return f.Value
			}
		}
		return ""
	}
	if r.Kind == card.KindSend {
		if r.Unsent {
			return "They allowed the send you were held on, but it could no longer be done, so nothing went:\n" +
				message.Quote(fact(card.FactName))
		}
		if a.Action == card.Accept && a.Pick != card.RejectOnce {
			return "They allowed the send you were held on, to the one named here, and it has gone:\n" +
				message.Quote(fact(card.FactName))
		}
		return "They refused the send you were held on, to the one named here, so nothing went:\n" +
			message.Quote(fact(card.FactName))
	}
	if r.Kind == card.KindCall {
		return callNote(e, r.State == card.StateWithdrawn, limit)
	}
	head := "This is their answer to the card you asked with. "
	asked := "\nYour question, in your own words:\n" + message.Quote(r.Message)
	switch {
	case a.Action == card.Decline:
		return head + "They declined it." + asked
	case a.Action == card.Cancel:
		return head + "They closed it without answering." + asked
	case a.Pick == "":
		return head + "They answered in their own words, which follow." + asked
	case r.Kind == card.KindConnector && a.Pick == card.AllowAlways:
		return head + "They gave you the connector " + e.Connector + "."
	case r.Kind == card.KindConnector:
		return head + "They did not give you the connector " + e.Connector + "."
	}
	i, err := strconv.Atoi(a.Pick)
	if err != nil || i < 0 {
		return head + "They pressed a button." + asked
	}
	if r.Kind == card.KindSkill && i < len(e.Skills) && e.Skills[i].Added != "" {
		name := ""
		for _, f := range r.Facts {
			if f.Name == card.FactName && f.Of == a.Pick {
				name = f.Value
			}
		}
		// The name is written elsewhere: one line, in quotation marks.
		return head + "They added the skill " + strconv.Quote(hubtool.OneName(name)) +
			". Read it with read_skill " + e.Skills[i].Added + "."
	}
	if r.Kind == card.KindContact && i < len(e.Targets) {
		return head + fmt.Sprintf("They picked: %s %s\n", a.Pick, e.Targets[i]) +
			"Picking a recipient approves no send: what you write to them is held as it would be." + asked
	}
	if i < len(r.Choices) {
		return head + fmt.Sprintf("They pressed the button in place %s, which you labelled:\n%s",
			a.Pick, message.Quote(strings.TrimSpace(r.Choices[i].Title))) + asked
	}
	return head + "They pressed a button." + asked
}
