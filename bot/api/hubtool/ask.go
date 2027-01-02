package hubtool

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/garamsh/garam/bot/api/tasktool"
)

// AskInChat is the tool a bot asks its person with, in the chat (garam ADR-0432). It is not among Tools: a
// place serves it, by AskTool, once it keeps cards a person can answer.
const AskInChat = "ask_in_chat"

// The kinds of card a bot asks for. What a place checks of each is its own, from garam's lib/card.
const (
	AskChoose    = "choose"
	AskContact   = "contact"
	AskSkill     = "skill"
	AskConnector = "connector"
)

// Asked is what a bot is told of a question that was asked.
const Asked = "Asked. End your turn now: their answer comes to you as a new message in this chat."

// AskDraft is what a bot asks, as it gave it: IDs and its own words.
type AskDraft struct {
	Kind      string      `json:"kind"`
	Question  string      `json:"question"`
	Context   string      `json:"context"`
	Multiple  bool        `json:"multiple"`
	Choices   []AskChoice `json:"choices"`
	Contacts  []string    `json:"contacts"`
	Skills    []string    `json:"skills"`
	Connector string      `json:"connector"`
}

// AskChoice is one label of a choose card, the line on it and whether the bot suggests it.
type AskChoice struct {
	Label       string `json:"label"`
	Note        string `json:"note"`
	Recommended bool   `json:"recommended"`
}

// Asks is the asking one bot does of the person it works for.
type Asks interface {
	// Ask puts d to them. It answers false where there is nobody to ask now, and an error whose words the
	// bot is told, among them that d is past a limit or names what the bot may not.
	Ask(ctx context.Context, d AskDraft) (asked bool, err error)
}

var (
	errNoAsks   = errors.New("the hub asks nobody for you: ask in your reply")
	errNotAsked = errors.New("nobody was asked: ask in your reply")
	errAskKind  = errors.New("choices are for choose, contacts for contact, skills for skill and " +
		"connector for connector: give only what your kind takes")
)

// IsAsk says whether name is the tool that asks.
func IsAsk(name string) bool { return name == AskInChat }

// The argument each kind alone takes, and what it says.
var askArguments = map[string]struct{ name, schema string }{
	AskChoose: {"choices", `{"type":"array","minItems":1,"maxItems":6,"description":"For choose: the answers ` +
		`you offer, in order; they can always answer in their own words instead",` +
		`"items":{"type":"object","properties":{` +
		`"label":{"type":"string","minLength":1,"maxLength":40,"description":"What the button says, unlike every other"},` +
		`"note":{"type":"string","minLength":1,"maxLength":100,"description":"A line on what choosing it brings about"},` +
		`"recommended":{"type":"boolean","description":"Set on the one you suggest, at most one unless multiple; ` +
		`it is shown as your suggestion"}},` +
		`"required":["label","note"],"additionalProperties":false}}`},
	AskContact: {"contacts", `{"type":"array","minItems":1,"maxItems":6,"items":{"type":"string"},` +
		`"description":"For contact: the ids of those to choose between, from ` + ListContacts + ` or ` + FindContacts +
		`. garam shows their names itself. What they pick says who is meant and allows nothing"}`},
	AskSkill: {"skills", `{"type":"array","minItems":1,"maxItems":3,"items":{"type":"string"},` +
		`"description":"For skill: the ids of skills you found, to add to you"}`},
	AskConnector: {"connector", `{"type":"string","description":"For connector: the id of the one to give you"}`},
}

// AskTool is AskInChat for a bot that may ask for kinds, those of this package, and takes only what they do.
func AskTool(kinds ...string) Tool {
	enum, err := json.Marshal(kinds)
	if err != nil {
		// A list of strings is always written.
		panic(err)
	}
	properties := []string{
		`"kind":{"type":"string","enum":` + string(enum) + `}`,
		`"question":{"type":"string","minLength":1,"maxLength":200,"description":"What you ask them, in a sentence or two"}`,
		`"context":` + tasktool.ContextSchema,
	}
	for _, kind := range kinds {
		if a, ok := askArguments[kind]; ok {
			properties = append(properties, `"`+a.name+`":`+a.schema)
		}
		if kind == AskChoose {
			properties = append(properties, `"multiple":{"type":"boolean","description":"For choose: whether they `+
				`may choose more than one"}`)
		}
	}
	return Tool{
		Name: AskInChat,
		Description: "Ask the person you work for, as a card in your chat with them. Ask only when you cannot go on " +
			"and the answer is theirs to give, one question at a time. Where you know the likely answers, offer them to " +
			"choose from. Then end your turn: the answer comes to you as a new message. Never ask for a password, a key " +
			"or a token." + tasktool.AloneRule,
		Schema: json.RawMessage(`{"type":"object","properties":{` + strings.Join(properties, ",") +
			`},"required":["kind","question","context"],"additionalProperties":false}`),
	}
}

func callAsk(ctx context.Context, asks Asks, arguments json.RawMessage) (Answer, error) {
	var d AskDraft
	if err := tasktool.Decode(arguments, &d); err != nil {
		return Answer{}, err
	}
	if !d.takesItsOwn() {
		return Answer{}, errAskKind
	}
	if err := d.explains(); err != nil {
		return Answer{}, err
	}
	asked, err := asks.Ask(ctx, d)
	if err != nil {
		return Answer{}, err
	}
	if !asked {
		return Answer{}, errNotAsked
	}
	return Answer{Text: Asked}, nil
}

// explains refuses a draft the person could not answer from its card alone.
func (d AskDraft) explains() error {
	if err := tasktool.CheckContext(d.Context); err != nil {
		return err
	}
	for _, one := range d.Choices {
		if err := tasktool.CheckNote(one.Label, one.Note); err != nil {
			return err
		}
	}
	return nil
}

// takesItsOwn says whether d holds no argument of a kind other than its
// own, which a place would otherwise drop without saying.
func (d AskDraft) takesItsOwn() bool {
	given := map[string]bool{
		AskChoose:    d.Choices != nil || d.Multiple,
		AskContact:   d.Contacts != nil,
		AskSkill:     d.Skills != nil,
		AskConnector: d.Connector != "",
	}
	for kind, is := range given {
		if is && kind != d.Kind {
			return false
		}
	}
	return true
}
