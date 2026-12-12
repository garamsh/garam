package material_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/material"
)

type memory struct{ got []material.Record }

func (m *memory) Add(_ context.Context, r material.Record) error {
	m.got = append(m.got, r)
	return nil
}

func (m *memory) Organizations(_ context.Context, bot string) ([]string, error) {
	var all []string
	for _, r := range m.got {
		if r.Bot == bot && !slices.Contains(all, r.Organization) {
			all = append(all, r.Organization)
		}
	}
	return all, nil
}

func (m *memory) Tagged(_ context.Context, kind material.Kind) ([]material.Tag, error) {
	var all []material.Tag
	for _, r := range m.got {
		tag := material.Tag{Item: r.Item, Organization: r.Organization}
		if r.Kind == kind && !slices.Contains(all, tag) {
			all = append(all, tag)
		}
	}
	return all, nil
}

// standing maps a participant to its organization; the bots of no
// organization map to the empty one, and a person is not in it.
type standing map[string]string

func (s standing) Standing(_ context.Context, id string) (string, bool, error) {
	org, bot := s[id]
	return org, bot, nil
}

type authors map[string]string

func (a authors) Author(_ context.Context, id string) (string, error) { return a[id], nil }

func newService(m *memory) material.Service {
	return material.NewService(m, standing{"ada": "", "reg-a": "a", "reg-b": "b"}, authors{"doc-a": "reg-a", "doc-own": "ada", "doc-person": "owner"},
		func() time.Time { return time.Unix(10, 0).UTC() })
}

func TestMessage_RecordsTheOrganizationOfARegisteredBotOnTheBotOnTheOtherSideAndOnItself(t *testing.T) {
	m := &memory{}
	require.NoError(t, newService(m).Message(t.Context(), material.KindMail, "m1", "reg-a", "ada"))
	assert.ElementsMatch(t, []material.Record{
		{Bot: "reg-a", Kind: material.KindMail, Item: "m1", Organization: "a", At: time.Unix(10, 0).UTC()},
		{Bot: "ada", Kind: material.KindMail, Item: "m1", Organization: "a", At: time.Unix(10, 0).UTC()},
	}, m.got)
}

func TestMessage_RecordsNothingBetweenBotsOfNoOrganizationOrWithAPerson(t *testing.T) {
	m := &memory{}
	s := newService(m)
	require.NoError(t, s.Message(t.Context(), material.KindChat, "m1", "ada", "ada"))
	require.NoError(t, s.Message(t.Context(), material.KindChat, "m2", "owner", "ada"))
	assert.Empty(t, m.got)
}

func TestMessage_OfAnOrganizationsMailToARegisteredBotIsThatBotsOwn(t *testing.T) {
	m := &memory{}
	require.NoError(t, newService(m).Message(t.Context(), material.KindMail, "m1", "org:a", "reg-a"))
	require.Len(t, m.got, 1)
	assert.Equal(t, "reg-a", m.got[0].Bot)
	assert.Equal(t, "a", m.got[0].Organization)
}

func TestDocument_IsOfTheOrganizationOfItsAuthorForEachBotThatHandlesIt(t *testing.T) {
	m := &memory{}
	s := newService(m)
	require.NoError(t, s.Document(t.Context(), "ada", "doc-a"))
	require.NoError(t, s.Document(t.Context(), "ada", "doc-own"))
	require.NoError(t, s.Document(t.Context(), "ada", "doc-person"))
	assert.Equal(t, []material.Record{{Bot: "ada", Kind: material.KindDocument, Item: "doc-a", Organization: "a", At: time.Unix(10, 0).UTC()}}, m.got)
}

func TestMixed_TwoOrganizationsReadFromWhatWasHandled(t *testing.T) {
	m := &memory{}
	s := newService(m)
	require.NoError(t, s.Message(t.Context(), material.KindMail, "m1", "reg-a", "ada"))
	require.NoError(t, s.Message(t.Context(), material.KindChat, "m2", "ada", "reg-b"))
	got, err := s.Organizations(t.Context(), "ada")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a", "b"}, got)
}

func TestDocument_OfAPersonOrAnUnknownAuthorIsOfNoOrganizationAndEndsNoRecord(t *testing.T) {
	m := &memory{}
	s := newService(m)
	for _, id := range []string{"doc-person", "doc-missing"} {
		require.NoError(t, s.Document(t.Context(), "reg-a", id))
	}
	assert.Empty(t, m.got)
	got, err := s.Organizations(t.Context(), "reg-a")
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestTagged_AnswersTheOrganizationOfEachItemOfAKind(t *testing.T) {
	m := &memory{}
	s := newService(m)
	require.NoError(t, s.Message(t.Context(), material.KindMail, "m1", "reg-a", "ada"))
	require.NoError(t, s.Message(t.Context(), material.KindChat, "c1", "reg-b", "ada"))

	got, err := s.Tagged(t.Context(), material.KindMail)
	require.NoError(t, err)
	assert.Equal(t, []material.Tag{{Item: "m1", Organization: "a"}}, got, "a chat is not a mail")
}
