package account_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
)

func botObject(namespace, name string) json.RawMessage {
	return json.RawMessage(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"namespace":"` +
		namespace + `","name":"` + name + `"},"spec":{}}`)
}

func TestClusterNamespace_IsTheOneTheDefaultClusterNamesThePerson(t *testing.T) {
	f := newFake()
	f.userGRN = "grn:root/iam/user/117421510527410544321"
	c, _ := signedIn(t, f)

	namespace, err := c.ClusterNamespace(t.Context())

	require.NoError(t, err)
	assert.Equal(t, "user-117421510527410544321", namespace)
}

func TestClusterNamespace_RefusesAPersonWithNoNamespaceName(t *testing.T) {
	c, _ := signedIn(t, newFake())

	_, err := c.ClusterNamespace(t.Context())

	require.Error(t, err)
}

func TestPlaceOnCluster_PlacesANewBotThenWritesItsNextGeneration(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)

	first, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)
	assert.Equal(t, account.ClusterBot{Name: "mira", Generation: 1}, first)
	other, err := c.PlaceOnCluster(t.Context(), "kai", botObject("user-u1", "kai"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), other.Generation)
	again, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)

	assert.Equal(t, account.ClusterBot{Name: "mira", Generation: 2}, again)
	bots, err := c.ClusterBots(t.Context())
	require.NoError(t, err)
	assert.Len(t, bots, 2, "the second placement of mira wrote over hers and made no third")
	var writes []string
	for _, change := range f.changes {
		method := strings.Fields(change)[0]
		if strings.Contains(change, "/me/default-cluster/declarations") && method != "GET" {
			writes = append(writes, method)
		}
	}
	assert.Equal(t, []string{"POST", "POST", "PUT"}, writes)
}

func TestClusterBots_AreEmptyWhereNothingWasPlacedAndSkipWhatIsNoBot(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	none, err := c.ClusterBots(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	f.placed = map[string]json.RawMessage{
		"decl-1": json.RawMessage(`{"kind":"WorkspaceClass","metadata":{"name":"standard"}}`),
		"decl-2": botObject("user-u1", "mira"),
	}
	f.order = []string{"decl-1", "decl-2"}

	bots, err := c.ClusterBots(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.ClusterBot{{Name: "mira", Generation: 1}}, bots)
}

func TestRemoveFromCluster_DeletesTheBotsDeclarationAndAnAbsentBotIsNoError(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	_, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)

	require.NoError(t, c.RemoveFromCluster(t.Context(), "mira"))
	require.NoError(t, c.RemoveFromCluster(t.Context(), "mira"))

	bots, err := c.ClusterBots(t.Context())
	require.NoError(t, err)
	assert.Empty(t, bots)
}

func TestPlaceOnCluster_AnswersARefusalWithItsKind(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.refuse = 403

	_, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))

	require.Error(t, err)
	assert.Equal(t, errorx.KindPermissionDenied, errorx.KindOf(err))
}
