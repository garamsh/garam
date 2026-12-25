package v1alpha1_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

func TestFit_KeepsTheBeginningAndEndOfAnOutputBetweenWholeCharacters(t *testing.T) {
	output := "머리" + strings.Repeat("한", 40<<10) + "꼬리"
	event := v1alpha1.Event{Type: v1alpha1.EventToolResult, Result: &v1alpha1.ToolResult{ID: "c", Output: output}}

	fitted := v1alpha1.Fit(event)

	require.Len(t, fitted, 1)
	kept, cut := fitted[0].Result.Output, fitted[0].Result.OutputCut
	require.NotNil(t, cut)
	assert.Equal(t, len(output), cut.Bytes)
	assert.True(t, utf8.ValidString(kept), "a character is cut in two")
	assert.LessOrEqual(t, len(kept), 32<<10)
	assert.True(t, strings.HasPrefix(output, kept[:cut.At]) && strings.HasPrefix(kept, "머리"))
	assert.True(t, strings.HasSuffix(output, kept[cut.At:]) && strings.HasSuffix(kept, "꼬리"))
	assert.Equal(t, output, event.Result.Output, "the given event is changed")
}

func TestFit_LeavesWhatFitsAsItIs(t *testing.T) {
	event := v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Subject: "ls", Input: json.RawMessage(`{"command": "ls"}`)}}

	assert.Equal(t, []v1alpha1.Event{event}, v1alpha1.Fit(event))
}

func TestFit_CutsTheLongStringsOfAnInputAndTheSubject(t *testing.T) {
	long := "begin" + strings.Repeat("<", 100<<10) + "end"
	input, err := json.Marshal(map[string]any{"file_path": "/data/a", "content": long, "count": 9007199254740993})
	require.NoError(t, err)

	call := v1alpha1.Fit(v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Input: input, Subject: long}})[0].Call

	var args struct {
		Path    string      `json:"file_path"`
		Content string      `json:"content"`
		Count   json.Number `json:"count"`
	}
	require.NoError(t, json.Unmarshal(call.Input, &args))
	assert.Equal(t, "/data/a", args.Path)
	assert.Equal(t, "9007199254740993", args.Count.String())
	assert.True(t, strings.HasPrefix(args.Content, "begin") && strings.HasSuffix(args.Content, "end"))
	assert.LessOrEqual(t, len(call.Input), 32<<10)
	assert.Equal(t, len(input), call.InputBytes)
	assert.True(t, strings.HasPrefix(call.Subject, "begin") && strings.HasSuffix(call.Subject, "end"))
	assert.LessOrEqual(t, len(call.Subject), 2<<10)
	assert.Equal(t, len(long), call.SubjectBytes)
}

// An answer writes U+2028 and U+2029 in six bytes, where the input holds them in three.
func TestFit_MeasuresAnInputAsAnAnswerWritesIt(t *testing.T) {
	input, err := json.Marshal(map[string]string{"content": "x"})
	require.NoError(t, err)
	input = json.RawMessage(strings.Replace(string(input), "x", strings.Repeat("\u2028\u2029", 5450), 1))
	require.LessOrEqual(t, len(input), 32<<10, "the input is long only as written in an answer")
	for name, event := range map[string]v1alpha1.Event{
		"a call":    {Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Input: input}},
		"an update": {Type: v1alpha1.EventToolUpdate, Update: &v1alpha1.ToolUpdate{ID: "c", Input: input}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, fitted := range v1alpha1.Fit(event) {
				fitted.Seq = 1
				var out bytes.Buffer
				encoder := json.NewEncoder(&out)
				encoder.SetEscapeHTML(false)
				require.NoError(t, encoder.Encode(v1alpha1.PageAfter([]v1alpha1.Event{fitted}, 0)))
				assert.LessOrEqual(t, out.Len(), v1alpha1.MaxEventPage)
			}
		})
	}
}

func TestFit_LeavesOutAnInputThatIsLongWithoutLongStrings(t *testing.T) {
	input := json.RawMessage("[" + strings.Repeat("1,", 40<<10) + "1]")

	call := v1alpha1.Fit(v1alpha1.Event{Type: v1alpha1.EventToolCall, Call: &v1alpha1.ToolCall{ID: "c", Input: input}})[0].Call

	assert.JSONEq(t, "{}", string(call.Input))
	assert.Equal(t, len(input), call.InputBytes)
}

func TestFit_SplitsALongMessageIntoPiecesThatJoinToIt(t *testing.T) {
	text := strings.Repeat("한 줄\n", 20<<10)

	pieces := v1alpha1.Fit(v1alpha1.Event{Type: v1alpha1.EventMessage, Task: "t", Parent: "p", Text: text})

	require.Greater(t, len(pieces), 1)
	var joined strings.Builder
	for i, piece := range pieces {
		assert.Equal(t, i > 0, piece.Continued)
		assert.Equal(t, "p", piece.Parent)
		assert.True(t, strings.HasSuffix(piece.Text, "\n"), "parted within a line")
		joined.WriteString(piece.Text)
	}
	assert.Equal(t, text, joined.String())
}

func TestPageAfter_AnswersAsManyEventsAsAPageHoldsAndGoesOnFromThere(t *testing.T) {
	var events []v1alpha1.Event
	for seq := range 5 {
		events = append(events, v1alpha1.Event{Seq: uint64(seq) + 1, Type: v1alpha1.EventMessage, Text: strings.Repeat("a", 20<<10)})
	}

	var seqs []uint64
	for after := uint64(0); after < 5; {
		page := v1alpha1.PageAfter(events, after)
		var out bytes.Buffer
		require.NoError(t, json.NewEncoder(&out).Encode(page))
		assert.LessOrEqual(t, out.Len(), v1alpha1.MaxEventPage)
		require.NotEmpty(t, page.Events)
		for _, e := range page.Events {
			seqs = append(seqs, e.Seq)
		}
		after = page.Next
	}

	assert.Equal(t, []uint64{1, 2, 3, 4, 5}, seqs)
	assert.Equal(t, v1alpha1.EventPage{Events: []v1alpha1.Event{}, Next: 7}, v1alpha1.PageAfter(events, 7))
}
