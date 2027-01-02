package bottasks

import (
	"context"
	"errors"
	"net/http"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// askTool is the tool a bot on a cluster asks with: it adds no skill and
// holds no send, and an administrator gives it its connectors.
var askTool = hubtool.AskTool(hubtool.AskChoose, hubtool.AskContact)

var (
	errAskKind = errors.New("you cannot ask with that kind of card here")
	// errAsksNotAnswered is a garam of before cards.
	errAsksNotAnswered = errors.New("cards are not answered here yet: ask in your reply")
	errAskUnsure       = errors.New("it is not known whether they were asked: ask in your reply")
)

// asks is what one bot asks, with a card, of whoever wrote the chat turn
// it is working on (hubtool.Asks). garam finds the turn and the person.
type asks struct{ as tasks }

var _ hubtool.Asks = asks{}

// cardDraft and what it holds are the body of askInBotChat.
type cardDraft struct {
	Kind     string       `json:"kind"`
	Message  string       `json:"message"`
	Context  string       `json:"context,omitempty"`
	Multiple bool         `json:"multiple,omitempty"`
	Choices  []cardChoice `json:"choices,omitempty"`
	Contacts []string     `json:"contacts,omitempty"`
}

type cardChoice struct {
	Label       string `json:"label"`
	Note        string `json:"note,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// Ask implements hubtool.Asks.
func (a asks) Ask(ctx context.Context, d hubtool.AskDraft) (bool, error) {
	if d.Kind != hubtool.AskChoose && d.Kind != hubtool.AskContact {
		return false, errAskKind
	}
	draft := cardDraft{
		Kind: d.Kind, Message: d.Question, Context: d.Context, Multiple: d.Multiple, Contacts: d.Contacts,
	}
	for _, one := range d.Choices {
		draft.Choices = append(draft.Choices, cardChoice{Label: one.Label, Note: one.Note, Recommended: one.Recommended})
	}
	err := a.as.send(ctx, call{
		method: http.MethodPost, path: "/v1/orgs/" + a.as.org + "/bot-cards", scope: []string{scopeSend}, body: draft,
		by: garamItself, unsure: errAskUnsure, absent: errAsksNotAnswered,
	}, nil)
	return err == nil, err
}
