package card_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/card"
)

func TestSchemaIsAnElicitationsFlatOne(t *testing.T) {
	got, err := card.Schema(card.Card{
		Kind:    card.KindContact,
		Choices: []card.Choice{{Const: "0"}, {Const: "1", Title: "Somebody else"}},
		Facts:   []card.Fact{{Name: card.FactName, Value: "Kim", Of: "0"}},
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"object","properties":{`+
		`"pick":{"type":"string","oneOf":[{"const":"0","title":"Kim"},{"const":"1","title":"Somebody else"}]},`+
		`"words":{"type":"string"}}}`, string(got))

	got, err = card.Schema(card.Card{Kind: card.KindSend, Choices: []card.Choice{{Const: card.AllowOnce, Title: "Send"}}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"object","properties":{"pick":{"type":"string","oneOf":[{"const":"allow_once","title":"Send"}]}}}`,
		string(got))
}
