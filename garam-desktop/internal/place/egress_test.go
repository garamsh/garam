package place_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func hostsOf(bot declared.Bot) []string {
	hosts := []string{}
	for _, e := range bot.Spec.Permissions.Egress {
		hosts = append(hosts, e.Host)
	}
	return hosts
}

func TestNarrowEgress_DeclaresTheHostsNotDeniedAndRestoresThemWhenAllowed(t *testing.T) {
	serve(t)
	client := place.New(nil)
	s := settings("Reviewer")
	s.Environment.Internet = []string{"github.com", "paste.example"}
	_, err := client.CreateBot(t.Context(), "mira", s)
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))

	narrowed := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com"}, hostsOf(narrowed), "the daemon is declared what the organization allows")
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com", "paste.example"}, described.Settings.Environment.Internet,
		"the form still shows what the owner declared")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", nil))

	restored := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com", "paste.example"}, hostsOf(restored))
	assert.Contains(t, restored.Annotations, place.AnnotationDeclaredEgress, "the bot stays one an organization governs")
}

func TestNarrowEgress_DenyingEveryHostDeclaresNone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"github.com"}))

	assert.Empty(t, hostsOf(rawBot(t, "mira")), "a Bot that declares no egress has no network")
}

func TestNarrowEgress_LeavesABotThatDeclaresWhatItWouldBeGivenAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"other.example"}))
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"other.example"}))

	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, before.Revision, after.Revision, "nothing is replaced, so the Bot is not restarted")
}

func TestUpdateBot_KeepsANarrowedBotNarrowedAndASavedHostWaits(t *testing.T) {
	serve(t)
	client := place.New(nil)
	s := settings("Reviewer")
	s.Environment.Internet = []string{"github.com", "paste.example"}
	_, err := client.CreateBot(t.Context(), "mira", s)
	require.NoError(t, err)
	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))
	next := settings("Reviewer")
	next.Environment.Internet = []string{"github.com", "paste.example", "example.com"}

	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	got := rawBot(t, "mira")
	assert.Equal(t, []string{"github.com"}, hostsOf(got), "neither the denied host nor the new one is declared by a save")
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, next.Environment.Internet, described.Settings.Environment.Internet, "the form shows what the owner saved")

	require.NoError(t, client.NarrowEgress(t.Context(), "mira", []string{"paste.example"}))
	assert.Equal(t, []string{"github.com", "example.com"}, hostsOf(rawBot(t, "mira")), "the next narrowing declares the new host")
}

func TestUpdateBot_LeavesABotNeverNarrowedAsTheOwnerSavedIt(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Reviewer"))
	require.NoError(t, err)
	next := settings("Reviewer")
	next.Environment.Internet = []string{"example.com"}

	require.NoError(t, client.UpdateBot(t.Context(), "mira", next))

	got := rawBot(t, "mira")
	assert.Equal(t, []string{"example.com"}, hostsOf(got))
	assert.NotContains(t, got.Annotations, place.AnnotationDeclaredEgress)
}
