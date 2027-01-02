// Package card holds the rules of the card a bot asks a person with
// (ADR-0432). The desktop app's hub and the platform keep their own
// rows and share these.
package card

import "time"

// Kind is what a card asks for.
type Kind string

// The kinds of card.
const (
	// KindChoose is a choice between labels the bot wrote.
	KindChoose Kind = "choose"
	// KindContact is a choice between contacts of the bot.
	KindContact Kind = "contact"
	// KindSkill is a skill to add to the bot.
	KindSkill Kind = "skill"
	// KindConnector is a connector to give the bot.
	KindConnector Kind = "connector"
	// KindSend is a held send, which garam makes a card of and no bot
	// asks for.
	KindSend Kind = "send"
	// KindCall is one call of a connector that waits for a press, which
	// garam makes a card of (ADR-0483).
	KindCall Kind = "call"
)

// State is where a card stands.
type State string

// The states of a card.
const (
	StateOpen      State = "open"
	StateAnswered  State = "answered"
	StateWithdrawn State = "withdrawn"
)

// The places of a send card's buttons, named as the Agent Client
// Protocol names the options of a permission.
const (
	AllowOnce   = "allow_once"
	AllowAlways = "allow_always"
	RejectOnce  = "reject_once"
)

// The buttons of a call that may or may not have been done.
const (
	SendAgain = "send_again"
	EndCall   = "end"
)

// FactName is the name of the fact that holds what a button's target
// is called.
const FactName = "name"

// Card is one question to a person.
type Card struct {
	ID   string
	Kind Kind
	// Message, Context and the choices' titles, notes and
	// recommendations are the bot's words.
	Message string
	// Context is what the person needs to know to answer from the card
	// alone, empty on a card made without one.
	Context string
	Choices []Choice
	// Multiple says that a press may take more than one choice.
	Multiple bool
	// Facts are what garam filled in, never the bot.
	Facts []Fact
	// Revision is the digest a press names.
	Revision string
	State    State
	// Answer is nil until the card is answered.
	Answer  *Answer
	AskedAt time.Time
}

// Choice is one button. Const is its place in the card, "0" on, or one
// of the send's places. Title is empty where only facts name the
// button.
type Choice struct {
	Const string
	Title string
	Note  string
	// Recommended marks the choice the bot suggests, on a choose card
	// alone.
	Recommended bool
}

// Fact is one thing garam says of a button's target. Of is the Const of
// the button it is of, empty for the card as a whole.
type Fact struct {
	Name  string
	Value string
	Of    string
}

// Action is how a person answered, in MCP elicitation's words.
type Action string

// The actions of an answer.
const (
	Accept  Action = "accept"
	Decline Action = "decline"
	Cancel  Action = "cancel"
)

// Answer is a person's answer. It holds a place in the card and no
// target: what a press does is read from the keeper's own row.
type Answer struct {
	Action Action
	// Pick is the Const of the button pressed. Of a Multiple card it is
	// set only where exactly one was.
	Pick string
	// Picks are the Consts pressed on a Multiple card, in the card's
	// order.
	Picks []string
	// Words is an answer in the person's own words.
	Words string
	By    string
	At    time.Time
}
