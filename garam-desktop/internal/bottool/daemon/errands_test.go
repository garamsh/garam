package daemon_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/hubtool"
)

// errands holds one bot, or does not know whose any is.
type errands struct {
	bot    string
	broken bool
	calls  []string
}

func (e *errands) Holds(_ context.Context, bot string) (bool, error) {
	if e.broken {
		return false, errors.New("the database is gone")
	}
	return bot == e.bot, nil
}

func (e *errands) Call(_ context.Context, bot, task, name string, arguments json.RawMessage) (hubtool.Answer, error) {
	e.calls = append(e.calls, bot+" "+task+" "+name+" "+string(arguments))
	if name == "list_secrets" {
		return hubtool.Answer{}, errors.New("no such tool")
	}
	return hubtool.Answer{Text: "done"}, nil
}

func TestServer_AnErrandsBotIsAnsweredByItsErrandAlone(t *testing.T) {
	h := placeHub(t, "ada", "bo")
	held := &errands{bot: "ada"}
	h.errands = held
	h.run(t, 0)
	m := h.ask(t, "ada", "hello")
	h.ask(t, "bo", "hello")

	assert.Equal(t, "done", text(t, h.call(t, "ada", "list_documents", map[string]any{})))
	refused := h.call(t, "ada", "list_secrets", map[string]any{})
	assert.True(t, refused.IsError, "a tool of the hub's is none of the errand's")
	assert.Equal(t, []string{"ada " + m.ID + " list_documents {}", "ada " + m.ID + " list_secrets {}"}, held.calls)

	assert.NotEqual(t, "done", text(t, h.call(t, "bo", "list_documents", map[string]any{})), "the owner's bot is answered as before")
	assert.Len(t, held.calls, 2)
}

func TestServer_AnswersNobodyWhereItCannotTellWhoseACallIs(t *testing.T) {
	h := placeHub(t, "ada")
	h.errands = &errands{broken: true}
	h.run(t, 0)
	h.ask(t, "ada", "hello")

	assert.True(t, h.call(t, "ada", "list_documents", map[string]any{}).IsError)
}
