package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/lib/card"
	"github.com/garamsh/garam/lib/skilltext"

	cardask "github.com/garamsh/garam/garam-desktop/internal/ask"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// offeredList is a public list, read at all unless unread.
type offeredList struct{ list catalog.List }

func (l *offeredList) Get() catalog.List { return l.list }

func (l *offeredList) Addable(id string) (catalog.Item, error) {
	if l.list.State != catalog.Current {
		return catalog.Item{}, catalog.ErrOld
	}
	for _, one := range l.list.Items {
		if one.ID == id {
			return one, nil
		}
	}
	return catalog.Item{}, catalog.ErrNotListed
}

func (l *offeredList) Freshen(context.Context) error { return nil }

func (l *offeredList) Read(context.Context) error { return nil }

func listedSkill(version int, body string) catalog.Item {
	return catalog.Item{
		ID: "mail", Version: version,
		Name: catalog.Words{Ko: "메일 답장", En: "Mail replies"}, Summary: catalog.Words{Ko: "답장 쓰기", En: "Writing replies"},
		Body: body, SHA256: skilltext.Sum(body),
	}
}

// offers is mira's and noor's skills, mira and noor the person's own
// bots, over a list that holds the skill mail.
func offers(t *testing.T) (skillOffers, *offeredList) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	for _, bot := range []string{"mira", "noor"} {
		_, err := db.ExecContext(t.Context(),
			"INSERT INTO participants (id, kind, name, role) VALUES (?, 'bot', ?, 'r')", bot, bot)
		require.NoError(t, err)
	}
	kept := skill.NewService(skillsqlite.New(db),
		func(_ context.Context, bot string) (bool, error) { return bot == "mira" || bot == "noor", nil }, time.Now)
	list := &offeredList{list: catalog.List{
		Items: []catalog.Item{listedSkill(1, "First.\n")}, State: catalog.Current, ReadAt: time.Now(),
	}}
	return skillOffers{kept: kept, list: list}, list
}

func found(t *testing.T, o skillOffers, bot, work string) []string {
	t.Helper()
	all, err := o.Find(t.Context(), bot, work)
	require.NoError(t, err)
	var ids []string
	for _, one := range all {
		ids = append(ids, one.ID)
	}
	return ids
}

func keptSkill(t *testing.T, o skillOffers, name string, to ...string) skill.Skill {
	t.Helper()
	s, err := o.kept.Create(t.Context(), skill.Draft{Name: name, Summary: "When.", Body: name + ".\n"},
		skill.Target{Bots: to})
	require.NoError(t, err)
	return s
}

func TestFind_AnswersWhatTheBotDoesNotHave(t *testing.T) {
	o, list := offers(t)
	own := keptSkill(t, o, "Mail archive", "noor")
	keptSkill(t, o, "Mail sorting", "mira")

	all, err := o.Find(t.Context(), "mira", "answer the mail")
	require.NoError(t, err)

	assert.ElementsMatch(t, []hubtool.FoundSkill{
		{ID: own.ID, Name: "Mail archive", Summary: "When.", From: "own"},
		{ID: "mail", Name: "Mail replies", Summary: "Writing replies", From: "public"},
	}, all, "once each, though it is matched in two languages")
	assert.Equal(t, []string{"mail"}, found(t, o, "mira", "메일 답장 좀"))
	assert.Empty(t, found(t, o, "stranger", "answer the mail"), "not the person's bot")

	list.list.State = catalog.Old
	assert.Equal(t, []string{own.ID}, found(t, o, "mira", "answer the mail"), "nothing of an old list")
}

func TestOfferAndAdd_APublicSkillGoesToThatBotAlone(t *testing.T) {
	o, _ := offers(t)
	offer, ok, err := o.offer(t.Context(), "mira", "mail")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "public", offer.From)
	assert.Equal(t, "First.\n", offer.Body)
	assert.False(t, offer.Given)

	id, err := o.add(t.Context(), "mira", offer.Pin)
	require.NoError(t, err)

	read, err := ownSkills{skills: o.kept}.Read(t.Context(), "mira", id)
	require.NoError(t, err, "read_skill reads it in the same turn's next call")
	assert.Equal(t, "First.\n", read.Body)
	others, err := o.kept.For(t.Context(), "noor")
	require.NoError(t, err)
	assert.Empty(t, others)
	offer, ok, err = o.offer(t.Context(), "mira", "mail")
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, offer.Given)
	assert.Empty(t, found(t, o, "mira", "answer the mail"))

	// The copy kept is what another bot is offered, and no second one is
	// made.
	offer, ok, err = o.offer(t.Context(), "noor", "mail")
	require.NoError(t, err)
	require.True(t, ok)
	again, err := o.add(t.Context(), "noor", offer.Pin)
	require.NoError(t, err)
	assert.Equal(t, id, again)
}

func TestAdd_RefusesAnotherTextThanThePinned(t *testing.T) {
	o, list := offers(t)
	offer, _, err := o.offer(t.Context(), "mira", "mail")
	require.NoError(t, err)

	list.list.Items = []catalog.Item{listedSkill(2, "Second.\n")}
	_, err = o.add(t.Context(), "mira", offer.Pin)
	assert.ErrorIs(t, err, card.ErrChanged)

	list.list.Items = []catalog.Item{listedSkill(1, "First.\n")}
	list.list.State = catalog.Old
	_, err = o.add(t.Context(), "mira", offer.Pin)
	assert.ErrorIs(t, err, catalog.ErrOld)

	own := keptSkill(t, o, "Mine", "noor")
	_, err = o.add(t.Context(), "mira", cardask.SkillPin{Source: cardask.SkillOwn, ID: own.ID, SHA256: "other"})
	assert.ErrorIs(t, err, card.ErrChanged)
	given, err := o.kept.For(t.Context(), "mira")
	require.NoError(t, err)
	assert.Empty(t, given)
}

func TestOffer_SaysNothingIsGoneFromAListNeverRead(t *testing.T) {
	o, list := offers(t)
	list.list = catalog.List{State: catalog.Old}

	_, _, err := o.offer(t.Context(), "mira", "mail")

	assert.ErrorIs(t, err, catalog.ErrOld)
}

func TestOffer_NoneForAnotherTextThanTheCopyKeptOrForABotThatIsNotThePersons(t *testing.T) {
	o, list := offers(t)
	offer, _, err := o.offer(t.Context(), "mira", "mail")
	require.NoError(t, err)
	_, err = o.add(t.Context(), "mira", offer.Pin)
	require.NoError(t, err)

	list.list.Items = []catalog.Item{listedSkill(2, "Second.\n")}
	_, ok, err := o.offer(t.Context(), "noor", "mail")
	require.NoError(t, err)
	assert.False(t, ok, "a new version is taken where what changed is seen")

	_, ok, err = o.offer(t.Context(), "stranger", "mail")
	require.NoError(t, err)
	assert.False(t, ok)
}
