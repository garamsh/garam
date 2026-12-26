package place_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func botDeclaring(name, role string) place.Declaration {
	return place.OfBot(v1alpha1.Bot{Bot: declared.Bot{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: declared.BotSpec{
			Persona: declared.Persona{Role: role},
			Agent:   declared.Agent{Harness: "claude-code"},
		},
	}})
}

func classDeclaring(name, cpu string) place.Declaration {
	return place.OfWorkspaceClass(v1alpha1.WorkspaceClass{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: v1alpha1.WorkspaceClassSpec{
			Provider: "container",
			Resources: v1alpha1.WorkspaceResources{
				CPU:    resource.MustParse(cpu),
				Memory: resource.MustParse("4Gi"),
				Disk:   resource.MustParse("20Gi"),
			},
		},
	})
}

func TestCreate_WritesAnObjectOfThePlacesOwn(t *testing.T) {
	serve(t)
	client := place.New(nil)

	held, err := client.Create(t.Context(), botDeclaring("mira", "Game Lead"))

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OwnerCluster, held.Owner)
	assert.Equal(t, v1alpha1.OriginAPI, held.Origin)
	assert.NotEmpty(t, held.Revision)
	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.Len(t, bots, 1)
	assert.Equal(t, "Game Lead", bots[0].Role)
	assert.Equal(t, held, bots[0].Held)
}

func TestCreate_OfAnObjectThePlaceHoldsChangesNothing(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.Create(t.Context(), botDeclaring("mira", "Game Lead"))
	require.NoError(t, err)

	_, err = client.Create(t.Context(), botDeclaring("mira", "Engineer"))

	require.ErrorIs(t, err, place.ErrExists)
	assert.NotErrorIs(t, err, place.ErrChanged)
	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Game Lead", bots[0].Role)
}

func TestReplace_TakesTheRevisionTheObjectHas(t *testing.T) {
	serve(t)
	client := place.New(nil)
	first, err := client.Create(t.Context(), botDeclaring("mira", "Game Lead"))
	require.NoError(t, err)

	second, err := client.Replace(t.Context(), botDeclaring("mira", "Engineer"), first.Revision)
	require.NoError(t, err)
	_, stale := client.Replace(t.Context(), botDeclaring("mira", "Designer"), first.Revision)
	_, absent := client.Replace(t.Context(), botDeclaring("kai", "Designer"), first.Revision)
	_, unnamed := client.Replace(t.Context(), botDeclaring("mira", "Designer"), "")

	assert.NotEqual(t, first.Revision, second.Revision)
	assert.ErrorIs(t, stale, place.ErrChanged)
	assert.ErrorIs(t, absent, place.ErrChanged)
	assert.ErrorIs(t, unnamed, place.ErrChanged)
	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.Len(t, bots, 1)
	assert.Equal(t, "Engineer", bots[0].Role)
}

func TestWorkspaceClasses_ReadsWhatWasCreatedAndReplaced(t *testing.T) {
	serve(t)
	client := place.New(nil)
	none, err := client.WorkspaceClasses(t.Context())
	require.NoError(t, err)
	assert.NotNil(t, none)
	assert.Empty(t, none)
	held, err := client.Create(t.Context(), classDeclaring("standard", "2"))
	require.NoError(t, err)
	_, err = client.Create(t.Context(), classDeclaring("large", "8"))
	require.NoError(t, err)
	held, err = client.Replace(t.Context(), classDeclaring("standard", "4"), held.Revision)
	require.NoError(t, err)

	classes, err := client.WorkspaceClasses(t.Context())

	require.NoError(t, err)
	require.Len(t, classes, 2)
	assert.Equal(t, "large", classes[0].Name)
	assert.Equal(t, "standard", classes[1].Name)
	assert.Equal(t, held, classes[1].Held)
	assert.Equal(t, "container", classes[1].Spec.Provider)
	assert.Equal(t, "4", classes[1].Spec.Resources.CPU.String())
}

func TestWrites_OfAFilesObjectAreReadOnly(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	client := place.New(nil)
	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	require.Equal(t, v1alpha1.OriginFile, bots[0].Origin)

	_, replaced := client.Replace(t.Context(), botDeclaring("mira", "Engineer"), bots[0].Revision)
	deleted := client.Delete(t.Context(), v1alpha1.OwnerCluster, v1alpha1.KindBot, "mira")

	assert.ErrorIs(t, replaced, place.ErrReadOnly)
	assert.ErrorIs(t, deleted, place.ErrReadOnly)
}

func TestDelete_RemovesTheOwnersObjectAlone(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.Create(t.Context(), botDeclaring("mira", "Game Lead"))
	require.NoError(t, err)

	other := client.Delete(t.Context(), "garam", v1alpha1.KindBot, "mira")
	require.ErrorIs(t, other, place.ErrOwnerConflict)
	require.NoError(t, client.Delete(t.Context(), v1alpha1.OwnerCluster, v1alpha1.KindBot, "mira"))

	bots, err := client.Bots(t.Context())
	require.NoError(t, err)
	assert.Empty(t, bots)
}
