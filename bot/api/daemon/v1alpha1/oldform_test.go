package v1alpha1_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

const oldBot = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira"},"spec":{` +
	`"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},"placement":"Shared","pool":"team",` +
	`"permissions":{"services":[{"name":"codehub","server":"https://codehub.example","audience":"codehub"}]},` +
	`"workspaces":[{"name":"home","template":{"class":"standard","lifetime":"Bot"}}]}}`

func TestParseObject_TakesTheOldFormAndPutsItBack(t *testing.T) {
	value, form, err := v1alpha1.ParseObject([]byte(oldBot))
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OldForm{Classes: map[string]string{"home": "standard"}, Pool: "team"}, form)
	assert.Empty(t, value.(*declaration.Bot).Spec.Permissions.Services[0].Scope)

	document, err := json.Marshal(value)
	require.NoError(t, err)
	assert.NotContains(t, string(document), "standard")
	document, err = form.Put(document)
	require.NoError(t, err)
	assert.JSONEq(t, specOf(t, []byte(oldBot)), specOf(t, document))
}

func TestBot_KeepsTheOldFormOverJSON(t *testing.T) {
	var bot v1alpha1.Bot
	require.NoError(t, json.Unmarshal([]byte(oldBot), &bot))
	assert.Equal(t, "standard", bot.OldForm.Classes["home"])
	document, err := json.Marshal(bot)
	require.NoError(t, err)
	assert.JSONEq(t, specOf(t, []byte(oldBot)), specOf(t, document))

	other := bot
	other.NameClass("home", "")
	document, err = json.Marshal(other)
	require.NoError(t, err)
	assert.NotContains(t, specOf(t, document), "class")
	assert.Equal(t, "standard", bot.OldForm.Classes["home"], "a copy is changed alone")
}

// A string of a Bot may hold any character its schema takes, written escaped where YAML takes it no
// other way.
func TestParseObject_TakesEveryCharacterAndPutsItBack(t *testing.T) {
	var every strings.Builder
	every.WriteString("\t\n\r")
	for r := ' '; r <= 0x10ffff; r++ {
		if r == 0x7f {
			// The schema refuses it, as the other control characters of ASCII.
			continue
		}
		if r < 0xd800 || r >= 0xe000 && r < 0x10000 || r&0xffff >= 0xfff0 {
			every.WriteRune(r)
		}
	}
	bot := func(soul string) []byte {
		document, err := v1alpha1.MarshalDocument(map[string]any{
			"apiVersion": "bot.garam.sh/v1alpha1", "kind": "Bot", "metadata": map[string]any{"name": "mira"},
			"spec": map[string]any{
				"persona": map[string]any{"role": "Helper", "soul": soul}, "agent": map[string]any{"harness": "claude-code"},
				"pool": "team",
			},
		})
		require.NoError(t, err)

		return document
	}
	var chunks []string
	for runes := []rune(every.String()); len(runes) > 0; {
		n := min(1000, len(runes))
		chunks, runes = append(chunks, string(runes[:n])), runes[n:]
	}
	for _, soul := range chunks {
		value, form, err := v1alpha1.ParseObject(bot(soul))
		require.NoError(t, err)
		require.Equal(t, soul, value.(*declaration.Bot).Spec.Persona.Soul)
		written, err := json.Marshal(value)
		require.NoError(t, err)
		written, err = form.Put(written)
		require.NoError(t, err)
		again, _, err := v1alpha1.ParseObject(written)
		require.NoError(t, err)
		require.Equal(t, soul, again.(*declaration.Bot).Spec.Persona.Soul)
	}
}

func specOf(t *testing.T, document []byte) string {
	t.Helper()
	var object struct {
		Spec json.RawMessage `json:"spec"`
	}
	require.NoError(t, json.Unmarshal(document, &object))

	return string(object.Spec)
}

func TestParseObject_RefusesWhatTheReleaseBeforeRefused(t *testing.T) {
	const pool = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"BotPool","metadata":{"name":"team"},"spec":{"maxBotsPerPod":5}}`
	const workspace = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Workspace","metadata":{"name":"shared"},"spec":{"class":"big"}}`
	for _, admitted := range []string{pool, workspace, oldBot} {
		_, _, err := v1alpha1.ParseObject([]byte(admitted))
		require.NoError(t, err, "control")
	}
	for name, c := range map[string][3]string{
		"a class that is no name":           {oldBot, `"class":"standard"`, `"class":"No Name"`},
		"a class that is no text":           {oldBot, `"class":"standard"`, `"class":5`},
		"an empty class":                    {oldBot, `"class":"standard"`, `"class":""`},
		"an unknown field beside the class": {oldBot, `"class":"standard"`, `"class":"standard","size":1`},
		"an empty scope":                    {oldBot, `"audience":"codehub"`, `"audience":"codehub","scope":[]`},
		"a Dedicated Bot naming a pool":     {oldBot, `"Shared"`, `"Dedicated"`},
		"a member twice":                    {oldBot, `"pool":"team"`, `"pool":"team","pool":"team"`},
		"a pool of no bots":                 {pool, `5`, `0`},
		"an unknown field of a pool":        {pool, `5`, `5,"x":1`},
		"a Workspace's class of no name":    {workspace, `"big"`, `"Big"`},
		"a kind there is not":               {workspace, `"Workspace"`, `"Agent"`},
		"another version":                   {pool, `v1alpha1`, `v1`},
	} {
		t.Run(name, func(t *testing.T) {
			changed := strings.Replace(c[0], c[1], c[2], 1)
			require.NotEqual(t, c[0], changed)
			_, _, err := v1alpha1.ParseObject([]byte(changed))
			assert.Error(t, err)
		})
	}
}
