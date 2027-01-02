package bottool_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

const (
	aHead  = `"0123456789012345678901234567890123456789"`
	aMerge = `{"repository":"o/r","number":7,"head":` + aHead + `,"how":"squash","why_asked":"nothing"}`
)

// heavyCalls are one call of each heavy write.
var heavyCalls = []bottool.Call{
	call(bottool.MergePullRequest, aMerge),
	call(bottool.ApprovePullRequest, `{"repository":"o/r","number":7,"commit":`+aHead+`}`),
	call(bottool.StartWorkflow, `{"repository":"o/r","workflow":"ci.yml"}`),
	call(bottool.PublishRelease, `{"repository":"o/r","tag":"v1"}`),
}

func automationsTurn() *message.Message {
	m := ownersWords()
	m.Own, m.Automation = false, "a1"
	return m
}

func namingHeavy() bottool.Option {
	var tools []string
	for _, c := range heavyCalls {
		tools = append(tools, c.Name)
	}
	return bottool.WithAutomations(allowList{tools: tools})
}

var allOn = githubread.Switches{Merge: true, Workflows: true, Releases: true}

// The owner's chat makes a heavy write, whatever the switches, and is
// asked where the turn bears outside words, a narrow mark among them.
func TestCall_AHeavyWriteOfTheOwnersChat(t *testing.T) {
	for name, c := range map[string]struct {
		marked  bool
		writers int64
	}{
		"unmarked":      {},
		"a narrow mark": {marked: true, writers: 100},
		"a marked turn": {marked: true},
	} {
		t.Run(name, func(t *testing.T) {
			for _, heavy := range heavyCalls {
				kept := &messages{handles: ownersWords()}
				if c.marked {
					kept.turns = map[string]message.Marks{"mira/t1": message.MarkOutside}
					kept.writers = map[string]int64{"mira/t1": c.writers}
				}
				github, cards := &writing{}, &askedCalls{}
				s := writingService(kept, github, bottool.WithCards(cards))

				got := s.Call(t.Context(), heavy)

				require.False(t, got.Failed, got.Text)
				assert.Equal(t, !c.marked, len(github.made) == 1, heavy.Name)
				assert.Equal(t, c.marked, len(cards.asked) == 1, heavy.Name)
			}
		})
	}
}

// Nobody watches an automation, so its heavy write takes the switch.
func TestCall_AnAutomationsHeavyWriteTakesTheSwitch(t *testing.T) {
	for _, on := range []githubread.Switches{{}, allOn} {
		for _, heavy := range heavyCalls {
			github := &writing{on: on}
			s := writingService(&messages{handles: automationsTurn()}, github, namingHeavy())

			got := s.Call(t.Context(), heavy)

			assert.Equal(t, on != allOn, got.Failed, got.Text)
			assert.Equal(t, on == allOn, len(github.made) == 1, heavy.Name)
		}
	}
}

// What may have an objection the bot was not shown is merged only on the
// owner's press, though the switch is on.
func TestCall_AMergeWithUnseenWordsIsTheOwnersToAllow(t *testing.T) {
	const why = "It comes from a fork."
	github, cards := &writing{on: allOn, unseen: why}, &askedCalls{}
	s := writingService(&messages{handles: ownersWords()}, github, bottool.WithCards(cards))

	got := s.Call(t.Context(), heavyCalls[0])

	require.False(t, got.Failed, got.Text)
	assert.Empty(t, github.made)
	require.Len(t, cards.asked, 1)
	assert.True(t, cards.asked[0].Own)
	assert.EqualValues(t, 100, cards.asked[0].Repository)
	assert.Contains(t, string(cards.asked[0].Arguments), why)
	assert.NotContains(t, string(cards.asked[0].Arguments), "nothing")

	unwatched := writingService(&messages{handles: automationsTurn()}, github, namingHeavy())
	got = unwatched.Call(t.Context(), heavyCalls[0])

	assert.True(t, got.Failed, got.Text)
	assert.Contains(t, got.Text, why)
	assert.Empty(t, github.made)
}

// The press does the write, held to the repository the card was made of.
func TestConfirmed_MakesTheWriteOfTheRepositoryAsked(t *testing.T) {
	github := &writing{}
	s := writingService(&messages{}, github)

	got := s.Confirmed(t.Context(), "mira", 100, bottool.MergePullRequest, []byte(aMerge))

	require.True(t, got.Done, got.Text)
	require.Len(t, github.made, 1)
	assert.EqualValues(t, 100, github.seen)

	github.err = githubread.ErrUnsettled
	got = s.Confirmed(t.Context(), "mira", 100, bottool.MergePullRequest, []byte(aMerge))
	assert.False(t, got.Done || got.NotSent, got.Text)
}

func TestConfirmed_WritesNothingForABotWithNoSandbox(t *testing.T) {
	github := &writing{}
	kept := &messages{given: map[string][]string{"mira": {"github"}}}
	unisolated := func(context.Context, string) (bool, error) { return true, nil }
	s := bottool.NewService(kept, writers{}, newDocuments(), newBoard(), bottool.Coworks{}, githubOwned(), nil,
		never, bottool.WithGitHubWrites(github), bottool.WithUnisolated(unisolated))

	got := s.Confirmed(t.Context(), "mira", 100, bottool.MergePullRequest, []byte(aMerge))

	assert.True(t, got.NotSent, got.Text)
	assert.Contains(t, got.Text, "sandbox")
	assert.Empty(t, github.made)
}

// An ordinary write the owner has to confirm is a card in their chat,
// and refused where nobody can be asked.
func TestCall_AMarkedWriteIsAskedOnlyInTheOwnersChat(t *testing.T) {
	for name, handles := range map[string]*message.Message{
		"the owner's chat": ownersWords(), "an automation": automationsTurn(),
	} {
		t.Run(name, func(t *testing.T) {
			kept := &messages{handles: handles, turns: map[string]message.Marks{"mira/t1": message.MarkOutside}}
			github, cards := &writing{}, &askedCalls{}
			s := writingService(kept, github, bottool.WithCards(cards),
				bottool.WithAutomations(allowList{tools: []string{bottool.CommentOnGitHub}}))

			got := s.Call(t.Context(), call(bottool.CommentOnGitHub, aComment))

			chat := handles.Automation == ""
			assert.Equal(t, !chat, got.Failed, got.Text)
			assert.Equal(t, chat, len(cards.asked) == 1)
			assert.Empty(t, github.made)
		})
	}
}
