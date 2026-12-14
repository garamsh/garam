package bottool

import (
	"context"
	"encoding/json"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

var askOwnerTool = Tool{
	Name: AskOwner,
	Description: "Ask the owner to choose, when you cannot go on without them: a question and what they may answer. " +
		"retry runs the task you have in hand again, leave lets it be, reply has them answer in your chat. " +
		"It waits in their inbox and does not wake you; their answer, if it is a chat, does.",
	Schema: json.RawMessage(`{"type":"object","properties":{` +
		`"question":{"type":"string","description":"What you ask, in a sentence or two"},` +
		`"choices":{"type":"array","items":{"type":"string","enum":["retry","leave","reply"]},` +
		`"description":"What the owner may answer; leave and reply if none"}},` +
		`"required":["question"],"additionalProperties":false}`),
}

type askOwnerArguments struct {
	Question string           `json:"question"`
	Choices  []message.Choice `json:"choices"`
}

// askOwner keeps the calling bot's question to the owner.
func (s *service) askOwner(ctx context.Context, c Call) (any, error) {
	var a askOwnerArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	asked, err := s.messages.AskOwner(ctx, c.Bot, a.Question, a.Choices)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": asked.ID, "choices": asked.Choices, "note": "the owner has been asked"}, nil
}
