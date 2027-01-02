package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// namedParticipants holds the owner's bot mira, the seat's bot sam, a
// person and a group whose lead is mira.
type namedParticipants struct{}

func (namedParticipants) Resolve(_ context.Context, id string) (participant.Participant, error) {
	switch id {
	case "mira", "sam", "unreadable":
		return participant.Participant{ID: id, Kind: participant.KindBot}, nil
	case "owner":
		return participant.Participant{ID: id, Kind: participant.KindPerson}, nil
	case "team":
		return participant.Participant{ID: "mira", Kind: participant.KindBot}, nil
	}
	return participant.Participant{}, participant.ErrUnknown
}

func TestOwnBots_AreTheParticipantBotsNoOrganizationRegistered(t *testing.T) {
	personal := ownBots(namedParticipants{}, func(_ context.Context, bot string) (bool, error) {
		if bot == "unreadable" {
			return false, errors.New("no answer")
		}
		return bot == "sam", nil
	})

	for bot, want := range map[string]bool{
		"mira": true, "sam": false, "owner": false, "team": false,
		// The bot of a task and the one reading a request from outside.
		"errand-1": false,
	} {
		got, err := personal(t.Context(), bot)
		require.NoError(t, err, bot)
		assert.Equal(t, want, got, bot)
	}
	got, err := personal(t.Context(), "unreadable")
	require.Error(t, err)
	assert.False(t, got)
}

func TestOwnSkills_AnswersTheBotsOwnAndRefusesAnothers(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, bot := range []string{"mira", "noor"} {
		_, err := db.ExecContext(t.Context(),
			"INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'r')", bot, bot)
		require.NoError(t, err)
	}
	kept := skill.NewService(skillsqlite.New(db), func(context.Context, string) (bool, error) { return true, nil }, time.Now)
	mine, err := kept.Create(t.Context(), skill.Draft{Name: "Mine", Summary: "When.", Body: "Do.\n"},
		skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)
	skills := ownSkills{skills: kept}

	listed, err := skills.List(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []hubtool.Skill{{ID: mine.ID, Name: "Mine", Summary: "When.", From: "owner", Places: []hubtool.SkillPlace{{Kind: "bot"}}}}, listed)
	text, err := skills.Read(t.Context(), "mira", mine.ID)
	require.NoError(t, err)
	assert.Equal(t, hubtool.SkillText{Name: "Mine", Body: "Do.\n"}, text)

	every, err := kept.Create(t.Context(), skill.Draft{Name: "Every", Summary: "When.", Body: "Do.\n"},
		skill.Target{AllBots: true})
	require.NoError(t, err)
	listed, err = skills.List(t.Context(), "noor")
	require.NoError(t, err)
	assert.Equal(t, []hubtool.Skill{{
		ID: every.ID, Name: "Every", Summary: "When.", From: "owner",
		Places: []hubtool.SkillPlace{{Kind: "all_bots"}},
	}}, listed)

	for _, on := range []bool{false, true} {
		_, err = kept.SwitchAll(t.Context(), every.ID, on)
		require.NoError(t, err)
		listed, err = skills.List(t.Context(), "noor")
		require.NoError(t, err)
		assert.Len(t, listed, map[bool]int{false: 0, true: 1}[on])
		_, err = skills.Read(t.Context(), "noor", every.ID)
		if on {
			assert.NoError(t, err)
		} else {
			assert.ErrorIs(t, err, hubtool.ErrUnknownSkill, "turned off is read no more")
		}
	}
	_, err = kept.SwitchAll(t.Context(), every.ID, false)
	require.NoError(t, err)

	listed, err = skills.List(t.Context(), "noor")
	require.NoError(t, err)
	assert.Empty(t, listed)
	for _, id := range []string{mine.ID, "p-nothing"} {
		_, err = skills.Read(t.Context(), "noor", id)
		assert.ErrorIs(t, err, hubtool.ErrUnknownSkill)
	}
}
