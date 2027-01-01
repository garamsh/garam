package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/stretchr/testify/assert"
)

// ending is connectors whose every call ends one way.
type ending struct {
	connectors.Service
	answer connectors.Answer
	err    error
}

func (e ending) Call(context.Context, string, connectors.Call) (connectors.Answer, error) {
	return e.answer, e.err
}

func TestCardWorldCall_SaysNotSentOnlyOfWhatRanNoTool(t *testing.T) {
	refused := errors.Join(connectors.ErrNotSent, connectors.ErrCallRefused)
	for name, c := range map[string]struct {
		ending ending
		want   cardask.Outcome
	}{
		"done":               {ending{answer: connectors.Answer{Text: "7"}}, cardask.Outcome{Done: true, Text: "7"}},
		"the tool's isError": {ending{answer: connectors.Answer{Text: "no", Failed: true}}, cardask.Outcome{Failed: true, Text: "no"}},
		"no answer in time":  {ending{err: connectors.ErrTimeout}, cardask.Outcome{Text: connectors.ErrTimeout.Error()}},
		"no text, only an object": {ending{answer: connectors.Answer{Structured: json.RawMessage(`{"id":7}`)}},
			cardask.Outcome{Done: true, Text: `{"id":7}`}},
		"refused, never run": {ending{err: refused}, cardask.Outcome{NotSent: true, Text: refused.Error()}},
	} {
		t.Run(name, func(t *testing.T) {
			got := cardWorld{connectors: c.ending}.Call(t.Context(), "github", cardask.Place{}, "add_comment", json.RawMessage(`{}`))

			assert.Equal(t, c.want, got)
		})
	}
}
