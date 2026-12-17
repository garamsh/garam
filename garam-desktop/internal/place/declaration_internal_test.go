package place

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func botEntry(metadata string) v1alpha1.Entry {
	return v1alpha1.Entry{Object: []byte(`{"kind":"Bot","metadata":` + metadata + `,"spec":{"persona":{"role":"Lead"}}}`)}
}

func TestBotOf_NamesTheGaramDeclarationABotIsAppliedFrom(t *testing.T) {
	bot, ok := botOf(botEntry(`{"name":"mira","labels":{"bot.garam.sh/managed-by":"garam"},
		"annotations":{"bot.garam.sh/source":"grn:acme/iam/bot/d-7","bot.garam.sh/source-generation":"3",
		"garam.sh/cluster":"grn:acme/iam/instance/lab1"}}`))

	require.True(t, ok)
	assert.Equal(t, &GaramBot{Org: "acme", ID: "d-7"}, bot.Garam)
	// Control: the rest of the Bot is read as before.
	assert.Equal(t, "mira", bot.Name)
	assert.Equal(t, "Lead", bot.Role)
}

func TestBotOf_NamesNoDeclarationForThePlacesOwnBot(t *testing.T) {
	for name, metadata := range map[string]string{
		"unmarked":      `{"name":"mira"}`,
		"cluster-owned": `{"name":"mira","labels":{"bot.garam.sh/managed-by":"cluster"}}`,
		"malformed": `{"name":"mira","labels":{"bot.garam.sh/managed-by":"garam"},
			"annotations":{"garam.sh/cluster":"grn:acme/iam/instance/lab1"}}`,
		"another controller's": `{"name":"mira","labels":{"bot.garam.sh/managed-by":"example"},
			"annotations":{"bot.garam.sh/source":"grn:acme/iam/bot/d-7","bot.garam.sh/source-generation":"3"}}`,
		"garam's, its source no bot": `{"name":"mira","labels":{"bot.garam.sh/managed-by":"garam"},
			"annotations":{"bot.garam.sh/source":"grn:acme/iam/instance/lab1","bot.garam.sh/source-generation":"3"}}`,
	} {
		bot, ok := botOf(botEntry(metadata))

		require.True(t, ok, name)
		assert.Nil(t, bot.Garam, name)
	}
}
