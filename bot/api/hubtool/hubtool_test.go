package hubtool_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
)

// linking is a Cowork whose page p links links others.
type linking struct {
	hubtool.Cowork
	links int
	reads int
}

func (l *linking) Node(_ context.Context, id string) (hubtool.Node, error) {
	l.reads++
	n := hubtool.Node{ID: id, Name: id, Type: hubtool.NodePage}
	if id == "p" {
		for i := range l.links {
			n.Body += fmt.Sprintf("[n](node:n%d) ", i)
		}
	}
	return n, nil
}

func (*linking) Backlinks(context.Context, string) ([]hubtool.Node, error) { return nil, nil }

func TestCall_ReadsFiftyOfTheNodesAPageLinksAndSaysHowManyMore(t *testing.T) {
	for links, more := range map[int]string{50: "", 53: "(It links 3 more, not listed"} {
		c := &linking{links: links}

		a, err := hubtool.Call(t.Context(), hubtool.Place{Cowork: c}, hubtool.ReadNode, json.RawMessage(`{"id":"p"}`))

		require.NoError(t, err)
		assert.Equal(t, 51, c.reads)
		assert.Equal(t, 50, strings.Count(a.Text, "\n- [n"))
		if more == "" {
			assert.NotContains(t, a.Text, "It links")
		} else {
			assert.Contains(t, a.Text, more)
		}
	}
}

func TestCall_RefusesWhatThePlaceDoesNotReachAndAnyOtherToolItDoesNotServe(t *testing.T) {
	for name, want := range map[string]string{
		hubtool.SendMail: "the hub reaches no messages for you", hubtool.ReadNode: hubtool.ErrNoCowork.Error(),
		hubtool.ListComments: hubtool.ErrNoCowork.Error(), "create_bot": `the hub serves no tool "create_bot"`,
	} {
		_, err := hubtool.Call(t.Context(), hubtool.Place{}, name, json.RawMessage(`{}`))
		assert.EqualError(t, err, want, name)
	}
}

// TestTools_AreEachServedOnceWithASchemaThatTakesNothingElse holds that no tool shares a name with a task's
// and that each refuses an argument of no name of its own, so none names who calls.
func TestTools_AreEachServedOnceWithASchemaThatTakesNothingElse(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range append(tasktool.Tools(), hubtool.Tools()...) {
		assert.False(t, seen[tool.Name], tool.Name)
		seen[tool.Name] = true
		var schema struct {
			Type                 string `json:"type"`
			AdditionalProperties *bool  `json:"additionalProperties"`
		}
		require.NoError(t, json.Unmarshal(tool.Schema, &schema), tool.Name)
		assert.Equal(t, "object", schema.Type, tool.Name)
		require.NotNil(t, schema.AdditionalProperties, tool.Name)
		assert.False(t, *schema.AdditionalProperties, tool.Name)
	}
}
