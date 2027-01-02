package space_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/space"
)

// vectors reads one file of vectors/, which holds at least one case.
func vectors[T any](t *testing.T, name string) T {
	t.Helper()
	b, err := os.ReadFile("vectors/" + name)
	require.NoError(t, err)
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	var out T
	require.NoError(t, d.Decode(&out))
	return out
}

type mergeCase struct {
	Name               string
	Kind               space.Kind
	Base, Mine, Theirs json.RawMessage
	Choices            []space.Choice
	Want               space.Merged
}

func TestMerge_PutsTwoChangesTogetherAsTheVectorsSay(t *testing.T) {
	cases := vectors[[]mergeCase](t, "merge.json")
	require.NotEmpty(t, cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := space.Merge(c.Kind, c.Base, c.Mine, c.Theirs, c.Choices...)
			require.NoError(t, err)
			want, err := json.Marshal(c.Want)
			require.NoError(t, err)
			have, err := json.Marshal(got)
			require.NoError(t, err)
			assert.JSONEq(t, string(want), string(have))
		})
	}
}

// Whatever two devices write, each word of both is in what comes out: in
// the content, in a clash or in a refused move.
func TestMerge_LosesNoWordsOfEitherSide(t *testing.T) {
	words := []string{"base", "mine", "theirs", "mine\nbase", "base\ntheirs", "mine\nmore", "base\nbase"}
	for _, mine := range words {
		for _, theirs := range words {
			page := func(body string) json.RawMessage {
				b, err := json.Marshal(space.Page{Format: 1, Kind: "page", Body: body})
				require.NoError(t, err)
				return b
			}
			got, err := space.Merge(space.KindPage, page("base"), page(mine), page(theirs))
			require.NoError(t, err)
			all, err := json.Marshal(got)
			require.NoError(t, err)
			for _, side := range []string{mine, theirs} {
				for _, word := range strings.Split(side, "\n") {
					if word != "base" {
						assert.Contains(t, string(all), word, "%q and %q", mine, theirs)
					}
				}
			}
		}
	}
}

func TestMerge_RefusesWhatItCannotRead(t *testing.T) {
	page := json.RawMessage(`{"format":1}`)
	for name, c := range map[string]struct {
		kind         space.Kind
		mine, theirs string
		want         error
	}{
		"no object":             {space.KindPage, `{}`, `[]`, space.ErrContent},
		"a newer form":          {space.KindPage, `{"format":1}`, `{"format":2}`, space.ErrNewer},
		"a move with no ID":     {space.KindTask, `{}`, `{"moves":[{"move":"start"}]}`, space.ErrContent},
		"a question of no form": {space.KindTask, `{"questions":["q"]}`, `{}`, space.ErrContent},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := space.Merge(c.kind, page, json.RawMessage(c.mine), json.RawMessage(c.theirs))
			assert.ErrorIs(t, err, c.want)
		})
	}
}

func TestNext_IsTheStepTheVectorsSay(t *testing.T) {
	cases := vectors[[]struct {
		Name   string
		Local  space.Local
		Remote *space.Remote
		Want   space.Step
	}](t, "steps.json")
	require.NotEmpty(t, cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			assert.Equal(t, c.Want, space.Next(c.Local, c.Remote))
		})
	}
}

func TestAgreed_HoldsForOneOpeningAsTheVectorsSay(t *testing.T) {
	cases := vectors[[]struct {
		Name, Yes, OpenedAt string
		Want                bool
	}](t, "agreed.json")
	require.NotEmpty(t, cases)
	for _, c := range cases {
		assert.Equal(t, c.Want, space.Agreed(c.Yes, c.OpenedAt), c.Name)
	}
}

func TestTree_StandsAsTheVectorsSay(t *testing.T) {
	cases := vectors[struct {
		Arrange []struct {
			Name        string
			Nodes, Want []space.Node
			Under       struct {
				ID   string
				Want []string
			}
		}
		Between []struct{ A, B, Want string }
		Spread  []struct {
			N    int
			Want []string
		}
	}](t, "tree.json")
	require.NotEmpty(t, cases.Arrange)
	for _, c := range cases.Arrange {
		t.Run(c.Name, func(t *testing.T) {
			got := space.Arrange(c.Nodes)
			assert.Equal(t, c.Want, got)
			assert.Equal(t, c.Under.Want, space.Under(got, c.Under.ID))
		})
	}
	require.NotEmpty(t, cases.Between)
	for _, c := range cases.Between {
		assert.Equal(t, c.Want, space.Between(c.A, c.B), "between %q and %q", c.A, c.B)
	}
	require.NotEmpty(t, cases.Spread)
	for _, c := range cases.Spread {
		assert.Equal(t, c.Want, space.Spread(c.N))
	}
}

func TestPositions_LeaveRoomBeforeBetweenAndAfter(t *testing.T) {
	for _, n := range []int{1, 2, 17, 18, 500, 5000} {
		at := space.Spread(n)
		last := ""
		for _, p := range at {
			require.Less(t, last, p)
			between := space.Between(last, p)
			require.Less(t, last, between)
			require.Less(t, between, p)
			last = p
		}
		require.Less(t, last, space.Between(last, ""))
	}
}

func TestCalls_StartsABotAsTheVectorsSay(t *testing.T) {
	cases := vectors[[]struct {
		Name         string
		Act          space.Act
		PC           string
		Leased, Told bool
		Want         space.Call
	}](t, "calls.json")
	require.NotEmpty(t, cases)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			assert.Equal(t, c.Want, space.Calls(c.Act, c.PC, c.Leased, c.Told))
		})
	}
}

func TestWhole_IsTheDigestOfAllThatIsHeld(t *testing.T) {
	cases := vectors[[]struct {
		Name string
		Held []space.Held
		Want string
	}](t, "whole.json")
	require.NotEmpty(t, cases)
	for _, c := range cases {
		assert.Equal(t, c.Want, space.Whole(c.Held), c.Name)
	}
}

func TestWho_NamesABotWithItsPC(t *testing.T) {
	pc, bot, ok := space.BotOf("pc-1", "jin").Bot()
	assert.True(t, ok)
	assert.Equal(t, []string{"pc-1", "jin"}, []string{pc, bot})
	for _, w := range []space.Who{space.Owner, "", "bot:jin", "bot:/jin", "bot:pc-1/"} {
		_, _, ok := w.Bot()
		assert.False(t, ok, "%q", w)
	}
}

func TestSkill_ReachesTheBotsItIsGivenTo(t *testing.T) {
	here, there := space.BotOf("pc-1", "jin"), space.BotOf("pc-2", "jin")
	for name, c := range map[string]struct {
		skill       space.Skill
		here, there bool
	}{
		"all, on every PC":      {space.Skill{AllBots: true}, true, true},
		"all, turned off":       {space.Skill{AllBots: true, AllOff: true}, false, false},
		"one, and its namesake": {space.Skill{Bots: []space.Who{here}}, true, false},
		"none":                  {space.Skill{}, false, false},
	} {
		assert.Equal(t, c.here, c.skill.Reaches(here), name)
		assert.Equal(t, c.there, c.skill.Reaches(there), name)
		assert.False(t, c.skill.Reaches(space.Owner), name)
	}
	assert.Equal(t, space.Reference{Org: "o", Skill: "s", Version: 1}.ID(), space.Reference{Org: "o", Skill: "s", Version: 2}.ID())
	assert.NotEqual(t, space.Reference{Org: "o", Skill: "s"}.ID(), space.Reference{Org: "o", Skill: "t"}.ID())
}
