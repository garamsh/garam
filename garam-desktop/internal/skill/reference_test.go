package skill_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/skill"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
)

func reference(id string, bots ...string) skill.Reference {
	return skill.Reference{Org: "acme", Skill: id, Version: 1, Target: skill.Target{Bots: bots}}
}

func referredIDs(t *testing.T, s skill.Service, bot string) []string {
	t.Helper()
	refs, err := s.Referred(t.Context(), bot)
	require.NoError(t, err)
	ids := []string{}
	for _, r := range refs {
		ids = append(ids, r.Skill)
	}
	return ids
}

func TestReferences_KeepTheirBotsAsTheyAreAddedAndDropWithTheirOrganization(t *testing.T) {
	s, _ := open(t)
	require.NoError(t, s.Refer(t.Context(), reference("a", "mira")))
	again := reference("a", "noor")
	again.Version = 2
	require.NoError(t, s.Refer(t.Context(), again))
	other := reference("b", "mira")
	other.Org = "other"
	require.NoError(t, s.Refer(t.Context(), other))

	refs, err := s.References(t.Context())
	require.NoError(t, err)
	require.Len(t, refs, 2)
	assert.Equal(t, []string{"mira", "noor"}, refs[0].Bots)
	assert.Equal(t, 2, refs[0].Version)

	require.NoError(t, s.Retarget(t.Context(), "acme", "a", skill.Target{Bots: []string{"noor"}}))
	assert.Equal(t, []string{"b"}, referredIDs(t, s, "mira"))
	require.ErrorIs(t, s.TakeVersion(t.Context(), "acme", "nothing", 2), skill.ErrUnknown)

	s.Removed("noor")
	assert.Empty(t, referredIDs(t, s, "noor"))

	require.NoError(t, s.Left(t.Context(), "acme"))
	refs, err = s.References(t.Context())
	require.NoError(t, err)
	require.Len(t, refs, 1)
	assert.Equal(t, "other", refs[0].Org)
}

func TestReferences_CountWithTheSkillsABotIsGiven(t *testing.T) {
	s, _ := open(t)
	for i := range skill.MaxForABot - 1 {
		require.NoError(t, s.Refer(t.Context(), reference(strconv.Itoa(i), "mira")))
	}
	_, err := s.Create(t.Context(), draft("last"), skill.Target{Bots: []string{"mira"}})
	require.NoError(t, err)

	require.ErrorIs(t, s.Refer(t.Context(), reference("over", "mira")), skill.ErrBotFull)
	_, err = s.Create(t.Context(), draft("over"), skill.Target{Bots: []string{"mira"}})
	require.ErrorIs(t, err, skill.ErrBotFull)
	// Turning on again what reaches the bot adds nothing to it.
	require.NoError(t, s.Refer(t.Context(), reference("0", "mira")))
}

func TestTakeVersion_TakesAVersionWhereAChosenBotIsNoLongerThePersonsOwn(t *testing.T) {
	s, db := open(t)
	// sam joined an organization after it was chosen.
	_, err := db.ExecContext(t.Context(), "INSERT INTO participants (id, kind, name, role) VALUES ('sam', 'bot', 'sam', 'r')")
	require.NoError(t, err)
	require.NoError(t, skillsqlite.New(db).PutReference(t.Context(), reference("a", "sam")))

	require.NoError(t, s.TakeVersion(t.Context(), "acme", "a", 2))

	refs, err := s.References(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, refs[0].Version)
	assert.Equal(t, []string{"sam"}, refs[0].Bots)
	require.ErrorIs(t, s.Retarget(t.Context(), "acme", "a", skill.Target{Bots: []string{"sam"}}), skill.ErrNotABot)
}
