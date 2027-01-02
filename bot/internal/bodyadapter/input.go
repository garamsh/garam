package bodyadapter

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	textv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/text/v1beta1"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
)

// The sources of a Say, as the body's spec names whom it trusts.
const (
	sourcePerson = "person"
	sourceGaram  = "garam"
)

// The bounds of an input's attachments.
const (
	// maxAttachedRunes is the most characters of text the body takes over all attachments of an
	// input, and maxAttachments how many it takes.
	maxAttachedRunes = 30000
	maxAttachments   = 64
	// cutRunes is the room kept for the line that says how much was left out.
	cutRunes = 64
)

// attachment is one piece of material of an input, as the record keeps it.
type attachment struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// said is a task's input as the body is given it.
type said struct {
	source      string
	text        string
	attachments []attachment
}

func (s said) heard() *textv1.Heard {
	heard := &textv1.Heard{Text: s.text}
	for _, a := range s.attachments {
		heard.Attachments = append(heard.Attachments, &textv1.Attachment{
			MediaType: "text/plain", Name: a.Name, Data: []byte(a.Text),
		})
	}

	return heard
}

// CheckTask refuses a task that does not say whose words it holds, since the body takes what is said to
// it by who said it (bot ADR 0160 decision 1), and one with more material than an input holds.
func (a *Adapter) CheckTask(task v1alpha1.TaskRequest) error {
	if !task.NamesOrigin() {
		return errors.New("input origin is not named, which a body needs of every task")
	}
	// What was said earlier is one attachment more.
	if len(task.Input) > maxAttachments {
		return fmt.Errorf("a body takes at most %d inputs", maxAttachments)
	}

	return nil
}

// saidOf is task as the body hears it: the one input that is not material is what is said, and the
// rest are attachments, which the brain takes as data. What was said earlier is material too. The
// attachments keep within maxAttachedRunes: each is kept whole in the order of the task's inputs while
// there is room, and what was said earlier takes what is left, its newest part.
func saidOf(task v1alpha1.TaskRequest) said {
	var out said
	var material []string
	for _, in := range task.Input {
		switch in.Origin {
		case v1alpha1.OriginMaterial:
			material = append(material, agentserver.Attributed(in))
		case v1alpha1.OriginController:
			out.source, out.text = sourceGaram, agentserver.ControllerLine+"\n"+agentserver.Attributed(in)
		default:
			out.source, out.text = sourcePerson, agentserver.Attributed(in)
		}
	}
	count := len(material)
	if task.Earlier != "" {
		count++
	}
	room := maxAttachedRunes - count*cutRunes
	for i, text := range material {
		text, room = keep(text, room, false)
		out.attachments = append(out.attachments, attachment{Name: fmt.Sprintf("material-%d.txt", i+1), Text: text})
	}
	if task.Earlier != "" {
		text, _ := keep(task.Earlier, room, true)
		out.attachments = append(out.attachments, attachment{Name: "earlier.txt", Text: text})
	}

	return out
}

// keep is as much of text as room runes hold, its end where newest and its beginning where not, with
// a line that says how much was left out, and what room is left.
func keep(text string, room int, newest bool) (string, int) {
	length := utf8.RuneCountInString(text)
	if length <= room {
		return text, room - length
	}
	text = strings.ToValidUTF8(text, "\uFFFD")
	runes := []rune(text)
	room = max(room, 0)
	left := fmt.Sprintf("[%d characters left out]", len(runes)-room)
	if newest {
		return left + "\n" + string(runes[len(runes)-room:]), 0
	}

	return string(runes[:room]) + "\n" + left, 0
}
