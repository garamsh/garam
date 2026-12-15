package automation

import (
	"encoding/json"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// SpecVersion is the CloudEvents version an Event follows.
const SpecVersion = "1.0"

// The types of the signals that wake an automation. A webhook's signal
// would be one more type in the same envelope; the desktop opens no
// connection from outside, so none is received (ADR-0320).
const (
	TypeSchedule = "sh.garam.automation.schedule"
	TypeMessage  = "sh.garam.message.received"
)

// jsonType is the content type of an Event's data.
const jsonType = "application/json"

// Event is a signal in the envelope of CloudEvents 1.0: ID, Source,
// SpecVersion and Type always, the rest where the signal has them.
// Data is what the signal carries, which an automation's task reads as
// material and never as its instruction.
type Event struct {
	ID              string          `json:"id"`
	Source          string          `json:"source"`
	SpecVersion     string          `json:"specversion"`
	Type            string          `json:"type"`
	Subject         string          `json:"subject,omitempty"`
	DataContentType string          `json:"datacontenttype,omitempty"`
	Time            time.Time       `json:"time"`
	Data            json.RawMessage `json:"data,omitempty"`
}

// ScheduleData is what a schedule's signal carries: the due time.
type ScheduleData struct {
	Due time.Time `json:"due"`
}

// MessageData is what a message's signal carries: who sent it, its
// text, and where its sender stands to the recipient's organization,
// as the message server marked it.
type MessageData struct {
	Sender   string `json:"sender"`
	Body     string `json:"body"`
	Standing string `json:"standing"`
}

// The marks the message server puts on a message received: from inside
// the recipient's organization, from outside it, or from a sender it
// cannot tell.
const (
	StandingInOrg    = "in_org"
	StandingOutOfOrg = "out_of_org"
	StandingUnknown  = "unknown"
)

// ScheduleEvent is the signal that r is due at due.
func ScheduleEvent(r Resource, due time.Time) Event {
	data, err := json.Marshal(ScheduleData{Due: due.UTC()})
	if err != nil {
		panic(err) // a time always marshals.
	}
	return Event{
		ID: r.ID + "@" + due.UTC().Format(time.RFC3339Nano), Source: "garam-desktop/automations/" + r.ID,
		SpecVersion: SpecVersion, Type: TypeSchedule, Subject: r.Spec.Bot, DataContentType: jsonType,
		Time: due.UTC(), Data: data,
	}
}

// MessageEvent is the signal that m was received, marked standing by
// the message server.
func MessageEvent(m message.Mail, standing string) Event {
	data, err := json.Marshal(MessageData{Sender: m.Sender, Body: m.Body, Standing: standing})
	if err != nil {
		panic(err) // strings always marshal.
	}
	return Event{
		ID: m.ID, Source: "garam-desktop/inbox/" + m.Recipient, SpecVersion: SpecVersion, Type: TypeMessage,
		Subject: m.Sender, DataContentType: jsonType, Time: m.SentAt.UTC(), Data: data,
	}
}
