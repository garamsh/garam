package skill_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/skilltext"

	"github.com/garamsh/garam/garam-desktop/internal/skill"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// kinds is the owner's bots mira, noor and ines, and sam, who is not the
// owner's. Of "unreadable" nothing can be told.
func kinds(_ context.Context, bot string) (bool, error) {
	if bot == "unreadable" {
		return true, errors.New("no answer")
	}
	return bot == "mira" || bot == "noor" || bot == "ines", nil
}

func open(t *testing.T) (skill.Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, bot := range []string{"mira", "noor", "ines"} {
		_, err := db.ExecContext(t.Context(),
			"INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'r')", bot, bot)
		require.NoError(t, err)
	}
	// Each step is a second after the one before, so the order is fixed.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return skill.NewService(skillsqlite.New(db), kinds, func() time.Time {
		at = at.Add(time.Second)
		return at
	}), db
}

func draft(name string) skill.Draft {
	return skill.Draft{Name: name, Summary: "When.", Body: name + " text.\n"}
}

func names(t *testing.T, s skill.Service, bot string) []string {
	t.Helper()
	all, err := s.For(t.Context(), bot)
	require.NoError(t, err)
	var out []string
	for _, one := range all {
		out = append(out, one.Name)
	}
	return out
}

func TestFor_AnswersTheBotsOwnThenAllBots(t *testing.T) {
	s, _ := open(t)
	_, err := s.Create(t.Context(), draft("every"), skill.Target{AllBots: true})
	require.NoError(t, err)
	_, err = s.Create(t.Context(), draft("mira's"), skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)
	_, err = s.Create(t.Context(), draft("nobody's"), skill.Target{})
	require.NoError(t, err)

	for bot, want := range map[string][]string{
		"mira": {"mira's", "every"},
		"noor": {"every"},
		// A bot of a seat, of a task or of a request from outside.
		"sam": nil,
		// One whose kind cannot be told.
		"unreadable": nil,
	} {
		assert.Equal(t, want, names(t, s, bot), bot)
	}
}

func TestChanges_HoldFromTheNextCall(t *testing.T) {
	s, _ := open(t)
	made, err := s.Create(t.Context(), draft("one"), skill.Target{AllBots: true})
	require.NoError(t, err)

	edited, err := s.Edit(t.Context(), made.ID, skill.Draft{Name: "two", Summary: "Then.", Body: "a\r\nb\n"})
	require.NoError(t, err)
	assert.Equal(t, "a\nb\n", edited.Body)
	assert.Equal(t, skilltext.Sum("a\nb\n"), edited.SHA256)
	all, err := s.For(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, edited, all[0])

	_, err = s.Give(t.Context(), made.ID, skill.Target{Bots: []string{"noor", "noor"}})
	require.NoError(t, err)
	assert.Empty(t, names(t, s, "mira"))
	assert.Equal(t, []string{"two"}, names(t, s, "noor"))

	_, err = s.Give(t.Context(), made.ID, skill.Target{})
	require.NoError(t, err)
	assert.Empty(t, names(t, s, "noor"))

	require.NoError(t, s.Delete(t.Context(), made.ID))
	kept, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)
	_, err = s.Give(t.Context(), made.ID, skill.Target{})
	assert.ErrorIs(t, err, skill.ErrUnknown)
}

func TestRefused(t *testing.T) {
	s, _ := open(t)
	own, err := s.Create(t.Context(), draft("own"), skill.Target{})
	require.NoError(t, err)

	_, err = s.Create(t.Context(), skill.Draft{Name: "n", Body: "a\u202eb"}, skill.Target{})
	assert.Error(t, err, "a text that is not all seen")
	_, err = s.Edit(t.Context(), own.ID, skill.Draft{Name: "n", Body: " "})
	assert.Error(t, err, "no text")
	_, err = s.Create(t.Context(), draft("n"), skill.Target{Bots: []string{"sam"}})
	assert.ErrorIs(t, err, skill.ErrNotABot)
	_, err = s.Give(t.Context(), own.ID, skill.Target{Bots: []string{"sam"}})
	assert.ErrorIs(t, err, skill.ErrNotABot)
	_, err = s.Add(t.Context(), skill.Content{Draft: draft("n"), Kind: skill.KindOwn}, skill.Target{})
	assert.ErrorIs(t, err, skill.ErrKind)

	kept, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []skill.Skill{own}, kept)
}

func TestTakeNew_TakesTheTextThatWasSeen(t *testing.T) {
	s, _ := open(t)
	source := skill.Source{
		ID: "mail-reply", URL: "https://github.com/a/b", Path: "c/SKILL.md", Commit: strings.Repeat("a", 40), Version: 1,
		Author: "A", License: "Apache-2.0", LicenseText: "text", Left: 2,
	}
	added, err := s.Add(t.Context(), skill.Content{Draft: draft("old"), Kind: skill.KindPublic, Source: source}, skill.Target{AllBots: true})
	require.NoError(t, err)
	kept, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []skill.Skill{added}, kept, "the source, version and hash are kept")

	_, err = s.Edit(t.Context(), added.ID, draft("edited"))
	assert.ErrorIs(t, err, skill.ErrNotOwn)

	newer := skill.Content{Draft: draft("new"), Kind: skill.KindPublic, Source: source}
	newer.Source.Version = 2
	seen := skill.Seen(newer.Draft, 2)
	renamed, resaid, rewritten := newer.Draft, newer.Draft, newer.Draft
	renamed.Name, resaid.Summary, rewritten.Body = "another name", "another line", "another text\n"
	for why, shown := range map[string]string{
		"another name":    skill.Seen(renamed, 2),
		"another summary": skill.Seen(resaid, 2),
		"another text":    skill.Seen(rewritten, 2),
		"another version": skill.Seen(newer.Draft, 3),
	} {
		_, err = s.TakeNew(t.Context(), added.ID, newer, shown)
		assert.ErrorIs(t, err, skill.ErrChanged, why)
	}
	other := newer
	other.Kind = skill.KindGitHub
	_, err = s.TakeNew(t.Context(), added.ID, other, seen)
	assert.ErrorIs(t, err, skill.ErrKind)

	taken, err := s.TakeNew(t.Context(), added.ID, newer, seen)
	require.NoError(t, err)
	assert.Equal(t, 2, taken.Source.Version)
	assert.Equal(t, skilltext.Sum(newer.Body), taken.SHA256)
	assert.True(t, taken.AllBots)
	kept, err = s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []skill.Skill{taken}, kept)
}

func TestLimits_OfOneBot(t *testing.T) {
	s, _ := open(t)
	for i := range skill.MaxForABot - 1 {
		_, err := s.Create(t.Context(), draft(fmt.Sprint(i)), skill.Target{AllBots: true})
		require.NoError(t, err)
	}
	_, err := s.Create(t.Context(), draft("last"), skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)
	spare, err := s.Create(t.Context(), draft("spare"), skill.Target{})
	require.NoError(t, err)

	for why, target := range map[string]skill.Target{
		"the full bot":                   {Bots: []string{"mira"}},
		"all bots, one of which is full": {AllBots: true},
	} {
		_, err = s.Give(t.Context(), spare.ID, target)
		assert.ErrorIs(t, err, skill.ErrBotFull, why)
	}
	_, err = s.Create(t.Context(), draft("over"), skill.Target{AllBots: true})
	assert.ErrorIs(t, err, skill.ErrBotFull)
	_, err = s.Give(t.Context(), spare.ID, skill.Target{Bots: []string{"noor"}})
	assert.NoError(t, err, "a bot with room is given one more")
	assert.Len(t, names(t, s, "mira"), skill.MaxForABot)
}

func TestLimits_OfSkillsKept(t *testing.T) {
	s, _ := open(t)
	for i := range skill.MaxSkills {
		_, err := s.Create(t.Context(), draft(fmt.Sprint(i)), skill.Target{})
		require.NoError(t, err)
	}
	_, err := s.Create(t.Context(), draft("over"), skill.Target{})
	assert.ErrorIs(t, err, skill.ErrTooMany)
}

func TestSwitches(t *testing.T) {
	s, _ := open(t)
	every, err := s.Create(t.Context(), draft("every"), skill.Target{AllBots: true})
	require.NoError(t, err)
	mine, err := s.Create(t.Context(), draft("mine"), skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)

	_, err = s.Switch(t.Context(), every.ID, "mira", false)
	require.NoError(t, err)
	off, err := s.Switch(t.Context(), mine.ID, "mira", false)
	require.NoError(t, err)
	assert.Equal(t, []string{"mira"}, off.Off)
	assert.Equal(t, []string{"mira"}, off.Bots, "what is off is still given")
	assert.Empty(t, names(t, s, "mira"))
	assert.Equal(t, []string{"every"}, names(t, s, "noor"), "off for one bot alone")

	_, err = s.Switch(t.Context(), mine.ID, "mira", true)
	require.NoError(t, err)
	_, err = s.Switch(t.Context(), every.ID, "mira", true)
	require.NoError(t, err)
	assert.Equal(t, []string{"mine", "every"}, names(t, s, "mira"))

	_, err = s.SwitchAll(t.Context(), every.ID, false)
	require.NoError(t, err)
	assert.Empty(t, names(t, s, "noor"))
	kept, err := s.List(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 2)
	assert.True(t, kept[0].AllBots && kept[0].AllOff)
	_, err = s.SwitchAll(t.Context(), every.ID, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"every"}, names(t, s, "noor"))

	// A bot given a skill anew is given it on.
	_, err = s.Switch(t.Context(), mine.ID, "mira", false)
	require.NoError(t, err)
	_, err = s.Give(t.Context(), mine.ID, skill.Target{})
	require.NoError(t, err)
	_, err = s.Give(t.Context(), mine.ID, skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"mine", "every"}, names(t, s, "mira"))

	_, err = s.Switch(t.Context(), mine.ID, "sam", false)
	assert.ErrorIs(t, err, skill.ErrNotABot)
	_, err = s.SwitchAll(t.Context(), "p-nothing", false)
	assert.ErrorIs(t, err, skill.ErrUnknown)
}

func TestADeletedBot_IsForgotten(t *testing.T) {
	s, db := open(t)
	_, err := s.Create(t.Context(), draft("one"), skill.Target{Bots: []string{"mira", "noor"}})
	require.NoError(t, err)

	_, err = s.Switch(t.Context(), mustID(t, s), "mira", false)
	require.NoError(t, err)
	s.Removed("mira")
	kept, err := s.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"noor"}, kept[0].Bots)
	assert.Empty(t, kept[0].Off)

	// A participant that goes takes its rows with it.
	_, err = db.ExecContext(t.Context(), "DELETE FROM participants WHERE id = 'noor'")
	require.NoError(t, err)
	kept, err = s.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept[0].Bots)
}

// mustID is the ID of the one skill kept.
func mustID(t *testing.T, s skill.Service) string {
	t.Helper()
	kept, err := s.List(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	return kept[0].ID
}

func TestAddTo(t *testing.T) {
	s, _ := open(t)
	given := func(id string) []string {
		var out []string
		for _, bot := range []string{"mira", "noor"} {
			all, err := s.For(t.Context(), bot)
			require.NoError(t, err)
			for _, one := range all {
				if one.ID == id {
					out = append(out, bot)
				}
			}
		}
		return out
	}
	mine, err := s.Create(t.Context(), draft("mine"), skill.Target{Bots: []string{"noor"}})
	require.NoError(t, err)
	_, err = s.AddTo(t.Context(), mine.ID, "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"mira", "noor"}, given(mine.ID), "who had it keeps it")

	// Off for the bot is turned on for it and for no other.
	for _, bot := range []string{"mira", "noor"} {
		_, err = s.Switch(t.Context(), mine.ID, bot, false)
		require.NoError(t, err)
	}
	_, err = s.AddTo(t.Context(), mine.ID, "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"mira"}, given(mine.ID))

	// Given to all bots and turned off for all, it reaches this one alone.
	every, err := s.Create(t.Context(), draft("every"), skill.Target{AllBots: true})
	require.NoError(t, err)
	_, err = s.SwitchAll(t.Context(), every.ID, false)
	require.NoError(t, err)
	_, err = s.AddTo(t.Context(), every.ID, "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"mira"}, given(every.ID))

	given2, err := s.Create(t.Context(), draft("all"), skill.Target{AllBots: true})
	require.NoError(t, err)
	_, err = s.AddTo(t.Context(), given2.ID, "sam")
	assert.ErrorIs(t, err, skill.ErrNotABot, "one given to all bots takes no write, and still refuses")
	_, err = s.AddTo(t.Context(), mine.ID, "sam")
	assert.ErrorIs(t, err, skill.ErrNotABot)
	_, err = s.AddTo(t.Context(), "p-nothing", "mira")
	assert.ErrorIs(t, err, skill.ErrUnknown)
}
