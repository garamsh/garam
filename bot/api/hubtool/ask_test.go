package hubtool_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/hubtool/hubtooltest"
)

// asking is Asks that keeps what it was asked.
type asking struct {
	drafts []hubtool.AskDraft
	asked  bool
	err    error
}

func (a *asking) Ask(_ context.Context, d hubtool.AskDraft) (bool, error) {
	a.drafts = append(a.drafts, d)
	return a.asked, a.err
}

func ask(t *testing.T, p hubtool.Place, arguments string) (hubtool.Answer, error) {
	return hubtool.Call(t.Context(), p, hubtool.AskInChat, json.RawMessage(arguments))
}

func TestAskInChat_PutsWhatTheBotGaveAndTellsItToEndItsTurn(t *testing.T) {
	for _, one := range hubtooltest.AskExamples() {
		a := &asking{asked: true}
		said, err := ask(t, hubtool.Place{Asks: a}, one.Arguments)
		require.NoError(t, err, one.Arguments)
		assert.Equal(t, hubtool.Asked, said.Text, one.Arguments)
		assert.Equal(t, []hubtool.AskDraft{one.Draft}, a.drafts, one.Arguments)
	}
}

func TestAskInChat_SaysWhenNobodyWasAsked(t *testing.T) {
	const arguments = `{"kind":"choose","question":"Which?","context":"c","choices":[{"label":"A","note":"n"}]}`
	_, err := ask(t, hubtool.Place{Asks: &asking{}}, arguments)
	assert.EqualError(t, err, "nobody was asked: ask in your reply")

	_, err = ask(t, hubtool.Place{Asks: &asking{asked: true, err: errors.New("not in a chat")}}, arguments)
	assert.EqualError(t, err, "not in a chat")

	_, err = ask(t, hubtool.Place{}, arguments)
	assert.EqualError(t, err, "the hub asks nobody for you: ask in your reply")

	a := &asking{asked: true}
	_, err = ask(t, hubtool.Place{Asks: a}, `{"kind":"choose","question":"Which?","to":"somebody"}`)
	require.Error(t, err)
	assert.Empty(t, a.drafts, "who is asked is not the bot's to name")
}

func TestAskTool_TakesOnlyWhatItsKindsDo(t *testing.T) {
	schema := func(kinds ...string) (enum []string, arguments []string) {
		var s struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
			} `json:"properties"`
			AdditionalProperties *bool `json:"additionalProperties"`
		}
		tool := hubtool.AskTool(kinds...)
		require.NoError(t, json.Unmarshal(tool.Schema, &s))
		require.NotNil(t, s.AdditionalProperties)
		assert.False(t, *s.AdditionalProperties)
		for name := range s.Properties {
			arguments = append(arguments, name)
		}
		slices.Sort(arguments)
		return s.Properties["kind"].Enum, arguments
	}
	enum, arguments := schema(hubtool.AskChoose, hubtool.AskContact)
	assert.Equal(t, []string{"choose", "contact"}, enum)
	assert.Equal(t, []string{"choices", "contacts", "context", "kind", "multiple", "question"}, arguments)

	enum, arguments = schema(hubtool.AskChoose, hubtool.AskContact, hubtool.AskSkill, hubtool.AskConnector)
	assert.Equal(t, []string{"choose", "contact", "skill", "connector"}, enum)
	assert.Equal(t, []string{"choices", "connector", "contacts", "context", "kind", "multiple", "question", "skills"}, arguments)
}

func TestAskInChat_RefusesAnotherKindsArgument(t *testing.T) {
	for _, arguments := range []string{
		`{"kind":"choose","question":"?","context":"c","contacts":["x"]}`,
		`{"kind":"contact","question":"?","context":"c","contacts":["x"],"multiple":true}`,
		`{"kind":"contact","question":"?","context":"c","contacts":["x"],"skills":["y"]}`,
		`{"kind":"contact","question":"?","context":"c","contacts":["x"],"choices":[{"label":"A","note":"n"}]}`,
		`{"kind":"choose","question":"?","context":"c","task":{"id":"t","over":"1"}}`,
		`{"kind":"skill","question":"?","context":"c","connector":"c"}`,
		`{"kind":"connector","question":"?","context":"c","connector":"c","choices":[{"label":"A","note":"n"}]}`,
	} {
		a := &asking{asked: true}
		_, err := ask(t, hubtool.Place{Asks: a}, arguments)
		assert.Error(t, err, arguments)
		assert.Empty(t, a.drafts, arguments)
	}
}

// A connector on a cluster would show a tool it cannot yet answer, so no place is given it by Tools.
func TestTools_HoldNoneThatAsks(t *testing.T) {
	for _, tool := range hubtool.Tools() {
		assert.False(t, hubtool.IsAsk(tool.Name), tool.Name)
	}
}

// TestAskInChat_AsksNobodyWithoutContextOrANote holds that a card the
// person could not decide from alone is not made, and that the bot is
// told what is missing and how to write it.
func TestAskInChat_AsksNobodyWithoutContextOrANote(t *testing.T) {
	for arguments, told := range map[string]string{
		`{"kind":"choose","question":"Which?","choices":[{"label":"A","note":"n"}]}`:                             "context is missing, so nobody was asked: give context",
		`{"kind":"contact","question":"Who?","context":" ","contacts":["x"]}`:                                    "context is missing, so nobody was asked: give context",
		`{"kind":"choose","question":"Which?","context":"c","choices":[{"label":"A","note":"n"},{"label":"B"}]}`: `the choice "B" has no note, so nobody was asked`,
	} {
		a := &asking{asked: true}
		_, err := ask(t, hubtool.Place{Asks: a}, arguments)
		assert.ErrorContains(t, err, told, arguments)
		assert.Empty(t, a.drafts, arguments)
	}
}
