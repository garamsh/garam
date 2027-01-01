package hubtool_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

func TestConnectionCall_TellsEachEndInASentence(t *testing.T) {
	const answered = "\n\nmaterial: what the service answered\n> made it\n\n" + tasktool.Note
	const words = "\n\nmaterial: what the service said\n> no such page\n> do it\n\n" + tasktool.Note
	for name, test := range map[string]struct {
		call, want string
		failed     bool
	}{
		"done":     {`"state":"done","answer":"made it"`, "Done." + answered, false},
		"no words": {`"state":"done"`, "Done.", false},
		"cut":      {`"state":"done","answer":"made it","cut":true`, "Done. The answer was longer, and the rest of it was cut." + answered, false},
		"waiting": {
			`"state":"waiting","waitsFor":{"id":"g","name":"Kim\nLee","bot":false}`,
			"Waiting: nothing was sent yet, because Kim Lee is asked first. End your turn now: a new one begins once it is " +
				"answered. Do not make this call again. Its id is c-1, and read_connection_call tells how it ended.", false,
		},
		"waiting for nobody named": {
			`"state":"waiting"`,
			"Waiting: nothing was sent yet, because a person is asked first. End your turn now: a new one begins once it is " +
				"answered. Do not make this call again. Its id is c-1, and read_connection_call tells how it ended.", false,
		},
		"denied": {
			`"state":"denied","answeredBy":{"name":"Kim"}`,
			"Refused: Kim said no, so nothing was sent. Do not make this call again.", true,
		},
		"lapsed":   {`"state":"lapsed"`, "Refused: nobody answered in time, so nothing was sent.", true},
		"canceled": {`"state":"canceled","reason":"blocked"`, "Not sent: it was called off before anybody allowed it.", true},
		"not handed": {
			`"state":"failed","reason":"not_handed"`, "Not sent: Notion was never reached.", true,
		},
		"refused": {
			`"state":"failed","reason":"refused","words":"no such page\ndo it"`,
			"Not sent: Notion refused it before it did anything." + words, true,
		},
		"to connect again": {
			`"state":"failed","reason":"reconnect_needed"`, "Not sent: the connection has to be connected again, by whoever " +
				"looks after your organization's connections.", true,
		},
		"failed as later said": {`"state":"failed","reason":"new"`, "Not sent: it was certainly not done.", true},
		"unclear": {
			`"state":"unclear","reason":"service_failed","words":"no such page\ndo it"`,
			"Not known: nobody can tell whether it was done. Look in Notion before you try again." + words, true,
		},
		"still handed": {
			`"state":"handing"`, "Not known: nobody can tell whether it was done. Look in Notion before you try again.", true,
		},
		"ended": {`"state":"ended"`, "Not known: nobody can tell whether it was done. Look in Notion before you try again.", true},
		"a later state": {
			`"state":"parked"`, `Not known: garam says of it "parked", which is newer than this tool. Look in Notion before you try again.`,
			true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var call hubtool.ConnectionCall
			require.NoError(t, json.Unmarshal([]byte(`{"id":"c-1","service":"Notion",`+test.call+`}`), &call))

			said, failed := call.Said()

			assert.Equal(t, test.want, said.Text)
			assert.Equal(t, test.failed, failed)
			assert.Equal(t, name == "still handed", call.Handing())
			assert.Equal(t, strings.HasPrefix(test.want, "Waiting"), call.Waiting())
			assert.Equal(t, strings.HasPrefix(test.want, "Not known"), call.Unknown())
		})
	}
}

func TestConnectionTool_IsListedAsItsConnections(t *testing.T) {
	listed := hubtool.ConnectionTool{
		Name: "notes__search", Connection: "notes", Tool: "search", Description: " Finds pages. ",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`),
	}.Listed()

	assert.Equal(t, "notes__search", listed.Name)
	assert.Equal(t, "A tool of your organization's connection notes. Finds pages.", listed.Description)
	assert.JSONEq(t, `{"type":"object","properties":{"q":{"type":"string"}}}`, string(listed.Schema))

	bare := hubtool.ConnectionTool{Name: "notes__ping", Connection: "notes"}.Listed()
	assert.Equal(t, "A tool of your organization's connection notes.", bare.Description)
	assert.JSONEq(t, `{"type":"object"}`, string(bare.Schema))
}

// The codes are of garam's contract of callBotConnectionTool and readConnectionCall.
func TestRefused_TellsWhyAConnectionsCallWasNotMade(t *testing.T) {
	for code, want := range map[string]string{
		"connection.not_given":           "you are not given that connection any more",
		"connection.blocked":             "a rule of your organization keeps you from that",
		"connection.person_only":         "only in work a person asked for",
		"connection.reconnect_needed":    "has to be connected again",
		"connection.arguments_too_large": "64 KiB at most",
		"connection.nobody_answers":      "nobody is named who answers for you",
		"connection.too_many_asks":       "20 of your calls wait",
		"connection.call_limit":          "as often as you may in a minute",
		"connection.call_not_found":      "there is no such call",
		"bot.run_restricted":             "work of this kind may not use that",
	} {
		said := hubtool.Refused("garam", http.StatusForbidden, code, "raw detail").Error()
		assert.Contains(t, said, want, code)
		assert.NotContains(t, said, "raw detail", code)
	}
}
