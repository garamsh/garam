package cowork_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

const launch = "The goal is payment success.\nIf it fails RETRY LATER 😀 by itself.\nThe customer sees it as pending."

func startsAt(i int) *int { return &i }

// pinned is the place and the quote of words in body, which holds them
// once.
func pinned(t *testing.T, body, words string) (cowork.Span, cowork.Quote) {
	t.Helper()
	s, q, err := cowork.Pin(body, cowork.Quote{Text: words}, cowork.Hint{})
	require.NoError(t, err)
	return s, q
}

func TestCheckComment(t *testing.T) {
	require.NoError(t, cowork.CheckComment("2분으로 정해요"))
	require.NoError(t, cowork.CheckComment(strings.Repeat("a", cowork.MaxCommentBytes)))
	for name, s := range map[string]string{
		"blank":             " \n",
		"too long":          strings.Repeat("a", cowork.MaxCommentBytes+1),
		"control character": "a\x00b",
	} {
		assert.ErrorIs(t, cowork.CheckComment(s), cowork.ErrComment, name)
	}
}

func TestPin_CountsUTF16AndKeepsBothSides(t *testing.T) {
	s, q := pinned(t, launch, "by itself")
	assert.Equal(t, cowork.Span{Start: 56, End: 65}, s, "the emoji is two units")
	assert.Equal(t, "by itself", q.Text)
	assert.Equal(t, "ess.\nIf it fails RETRY LATER 😀 ", q.Before)
	assert.Equal(t, ".\nThe customer sees it as pendin", q.After)
	assert.False(t, q.Repeated)
}

func TestPin_NeverPicksBetweenTheSameWords(t *testing.T) {
	body := "- wait\n- wait\n- wait long"
	words := cowork.Quote{Text: "wait"}

	_, _, err := cowork.Pin(body, words, cowork.Hint{})
	require.ErrorIs(t, err, cowork.ErrPlaceRepeated)

	s, _, err := cowork.Pin(body, words, cowork.Hint{At: startsAt(9)})
	require.NoError(t, err)
	assert.Equal(t, cowork.Span{Start: 9, End: 13}, s, "the words the screen shows")

	_, _, err = cowork.Pin(body, words, cowork.Hint{At: startsAt(8)})
	require.ErrorIs(t, err, cowork.ErrPlaceRepeated, "a hint that does not meet the words settles nothing")

	s, _, err = cowork.Pin(body, words, cowork.Hint{Within: &cowork.Span{Start: 7, End: 13}})
	require.NoError(t, err)
	assert.Equal(t, cowork.Span{Start: 9, End: 13}, s, "the words of the block")

	s, _, err = cowork.Pin(body, cowork.Quote{Text: "wait", After: " long"}, cowork.Hint{})
	require.NoError(t, err)
	assert.Equal(t, cowork.Span{Start: 16, End: 20}, s, "the words between the sides given")
}

func TestPin_RefusesWhatThePageDoesNotHold(t *testing.T) {
	for name, tc := range map[string]struct {
		quote cowork.Quote
		want  error
	}{
		"other words":  {cowork.Quote{Text: "never written"}, cowork.ErrPlaceGone},
		"other sides":  {cowork.Quote{Text: "RETRY LATER", Before: "succeeds "}, cowork.ErrPlaceGone},
		"blank words":  {cowork.Quote{Text: " \n"}, cowork.ErrPlace},
		"no words":     {cowork.Quote{}, cowork.ErrPlace},
		"broken words": {cowork.Quote{Text: "a\xff"}, cowork.ErrPlace},
		"a long quote": {cowork.Quote{Text: strings.Repeat("a", cowork.MaxQuoteRunes+1)}, cowork.ErrPlace},
	} {
		_, _, err := cowork.Pin(launch, tc.quote, cowork.Hint{})
		assert.ErrorIs(t, err, tc.want, name)
	}
}

func TestHold_KeepsThePlaceWhoseWordsWereEdited(t *testing.T) {
	_, q := pinned(t, launch, "RETRY LATER")
	body := strings.Replace(launch, "RETRY LATER", "RETRY much LATER", 1)

	s, ok := cowork.Hold(body, cowork.Span{Start: 41, End: 57}, q)

	require.True(t, ok)
	assert.Equal(t, cowork.Span{Start: 41, End: 57}, s)
}

// Yjs leaves the two ends of a range whose words were deleted together:
// before the words a revert writes again, after those an undo brings
// back.
func TestHold_FindsTheWordsARevertBringsBack(t *testing.T) {
	want, q := pinned(t, launch, "RETRY LATER")
	for name, left := range map[string]cowork.Span{
		"written again after the point": {Start: want.Start, End: want.Start},
		"brought back before the point": {Start: want.End, End: want.End},
		"half of the words were left":   {Start: want.Start, End: want.Start + 5},
	} {
		s, ok := cowork.Hold(launch, left, q)
		require.True(t, ok, name)
		assert.Equal(t, want, s, name)
	}
}

func TestHold_FollowsWordsMovedWithWhatStoodBesideThem(t *testing.T) {
	_, q := pinned(t, launch, "RETRY LATER")
	body := "A new page.\n" + strings.Repeat("Filler. ", 10) + "\n" + launch

	s, ok := cowork.Hold(body, cowork.Span{}, q)

	require.True(t, ok)
	want, _ := pinned(t, body, "RETRY LATER")
	assert.Equal(t, want, s)
}

func TestHold_LosesThePlaceRatherThanGuess(t *testing.T) {
	_, q := pinned(t, launch, "RETRY LATER")
	rows := "| a | wait | 3 |\n| a | wait | 4 |"
	_, row, err := cowork.Pin(rows, cowork.Quote{Text: "wait"}, cowork.Hint{At: startsAt(6)})
	require.NoError(t, err)
	same := strings.Repeat("| a pending row | wait | nobody yet |\n", 5)
	_, repeated, err := cowork.Pin(same, cowork.Quote{Text: "wait"}, cowork.Hint{At: startsAt(56)})
	require.NoError(t, err)
	require.True(t, repeated.Repeated)

	for name, tc := range map[string]struct {
		body string
		left cowork.Span
		q    cowork.Quote
	}{
		"the words are gone":             {"The goal is payment success.", cowork.Span{Start: 28, End: 28}, q},
		"only a blank is left":           {"If it fails  by itself.", cowork.Span{Start: 12, End: 13}, q},
		"they stand elsewhere alone":     {"RETRY LATER is a song.\nIf it fails.", cowork.Span{Start: 34, End: 34}, q},
		"they stand twice":               {launch + "\n" + launch, cowork.Span{}, q},
		"the row below has the same one": {"| a | wait | 4 |", cowork.Span{Start: 6, End: 6}, row},
		"they were repeated from the start": {
			strings.Repeat("| a pending row | wait | nobody yet |\n", 3), cowork.Span{}, repeated,
		},
	} {
		_, ok := cowork.Hold(tc.body, tc.left, tc.q)
		assert.False(t, ok, name)
	}
}

func TestCarry(t *testing.T) {
	words := cowork.Span{Start: 10, End: 20}
	for name, tc := range map[string]struct {
		runs []cowork.Run
		want cowork.Span
	}{
		"nothing changed":     {[]cowork.Run{{0, 0, 40}}, cowork.Span{Start: 10, End: 20}},
		"put in before":       {[]cowork.Run{{0, 0, 4}, {4, 9, 36}}, cowork.Span{Start: 15, End: 25}},
		"put in at the start": {[]cowork.Run{{0, 0, 10}, {10, 13, 30}}, cowork.Span{Start: 13, End: 23}},
		"put in at the end":   {[]cowork.Run{{0, 0, 20}, {20, 23, 20}}, cowork.Span{Start: 10, End: 20}},
		"put in between":      {[]cowork.Run{{0, 0, 15}, {15, 18, 25}}, cowork.Span{Start: 10, End: 23}},
		"cut in front":        {[]cowork.Run{{0, 0, 5}, {14, 5, 26}}, cowork.Span{Start: 5, End: 11}},
		"cut out":             {[]cowork.Run{{0, 0, 8}, {25, 8, 15}}, cowork.Span{Start: 8, End: 8}},
		"written anew":        {nil, cowork.Span{}},
	} {
		assert.Equal(t, tc.want, cowork.Carry(words, tc.runs), name)
	}
}
