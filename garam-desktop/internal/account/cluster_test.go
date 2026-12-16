package account_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/session"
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
		if strings.Contains(change, "/v1/me/default-cluster/declarations") && method != "GET" {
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
	f.generation = map[string]int{"decl-1": 1, "decl-2": 1}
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

func TestPlaceOnCluster_SettlesDuplicatesOfTheNameToTheLeastIdentifier(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.placed = map[string]json.RawMessage{
		"decl-2": botObject("user-u1", "mira"),
		"decl-1": botObject("user-u1", "mira"),
		"decl-3": botObject("user-u1", "kai"),
	}
	f.generation = map[string]int{"decl-1": 1, "decl-2": 4, "decl-3": 1}
	f.order = []string{"decl-2", "decl-1", "decl-3"}

	placed, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))

	require.NoError(t, err)
	assert.Equal(t, account.ClusterBot{Name: "mira", Generation: 2}, placed, "decl-1 was the one written, and its next generation is 2")
	assert.Equal(t, []string{"decl-1", "decl-3"}, f.order, "decl-2 was deleted and the other bot was left")
}

func TestRemoveFromCluster_DeletesEveryDeclarationOfTheName(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	f.placed = map[string]json.RawMessage{
		"decl-1": botObject("user-u1", "mira"),
		"decl-2": botObject("user-u1", "mira"),
		"decl-3": botObject("user-u1", "kai"),
	}
	f.generation = map[string]int{"decl-1": 1, "decl-2": 1, "decl-3": 1}
	f.order = []string{"decl-1", "decl-2", "decl-3"}

	require.NoError(t, c.RemoveFromCluster(t.Context(), "mira"))

	assert.Equal(t, []string{"decl-3"}, f.order)
}

// Each route the person's placement takes, refused as the platform
// refuses: by a policy, by a plan's cap or the platform's own limits,
// and by being down. The kind is the one the page words.
func TestCluster_EveryRouteAnswersARefusalWithItsKind(t *testing.T) {
	routes := map[string]func(c *account.Client) error{
		"GET": func(c *account.Client) error {
			_, err := c.ClusterBots(t.Context())
			return err
		},
		"POST": func(c *account.Client) error {
			_, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
			return err
		},
		"PUT": func(c *account.Client) error {
			_, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
			return err
		},
		"DELETE": func(c *account.Client) error { return c.RemoveFromCluster(t.Context(), "mira") },
	}
	statuses := map[int]errorx.Kind{
		http.StatusForbidden:          errorx.KindPermissionDenied,
		http.StatusTooManyRequests:    errorx.KindResourceExhausted,
		http.StatusConflict:           errorx.KindFailedPrecondition,
		http.StatusServiceUnavailable: errorx.KindUnavailable,
	}
	for method, call := range routes {
		for status, kind := range statuses {
			f := newFake()
			c, _ := signedIn(t, f)
			// A bot already placed, so PUT and DELETE have one to reach.
			if method != "POST" {
				f.placed = map[string]json.RawMessage{"decl-1": botObject("user-u1", "mira")}
				f.generation = map[string]int{"decl-1": 1}
				f.order = []string{"decl-1"}
			}
			f.refusePersonal = map[string]int{method: status}

			err := call(c)

			require.Error(t, err, "%s %d", method, status)
			assert.Equal(t, kind, errorx.KindOf(err), "%s %d", method, status)
		}
	}
}

func TestCluster_ARefusedWriteLeavesThePlacementAsItWas(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	_, err := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)
	f.refusePersonal = map[string]int{"PUT": http.StatusTooManyRequests}

	_, err = c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	require.Error(t, err)
	f.refusePersonal = nil

	bots, err := c.ClusterBots(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []account.ClusterBot{{Name: "mira", Generation: 1}}, bots, "the refused write did not advance it")
}

func TestCluster_ADownPlatformIsUnavailableOnEveryRoute(t *testing.T) {
	f := newFake()
	srv := httptest.NewServer(f)
	path, err := account.SessionPath(t.TempDir())
	require.NoError(t, err)
	c := account.New(session.New(account.App, srv.URL, path, srv.Client()))
	_, err = c.StartSignIn(t.Context())
	require.NoError(t, err)
	require.NoError(t, c.FinishSignIn(t.Context()))
	srv.Close()

	_, listed := c.ClusterBots(t.Context())
	_, placed := c.PlaceOnCluster(t.Context(), "mira", botObject("user-u1", "mira"))
	removed := c.RemoveFromCluster(t.Context(), "mira")

	for name, err := range map[string]error{"list": listed, "place": placed, "remove": removed} {
		require.Error(t, err, name)
		assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err), name)
	}
}

func TestClusters_ListsTheClustersThePersonRegisteredAndNotTheDefaultOne(t *testing.T) {
	c, _ := signedIn(t, newFake())

	clusters, err := c.Clusters(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []account.Cluster{{Installation: "garam-bot-connector", Instance: "lab1", Name: "home lab"}}, clusters,
		"the default cluster and an installation that hosts no bots are not listed")
}

func TestPlaceOnClusterAt_WritesUnderTheRegisteredInstanceAndNotTheDefaultRoute(t *testing.T) {
	f := newFake()
	c, _ := signedIn(t, f)
	lab := account.Cluster{Installation: "garam-bot-connector", Instance: "lab1", Name: "home lab"}

	placed, err := c.PlaceOnClusterAt(t.Context(), lab, "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)
	assert.Equal(t, account.ClusterBot{Name: "mira", Generation: 1}, placed)
	again, err := c.PlaceOnClusterAt(t.Context(), lab, "mira", botObject("user-u1", "mira"))
	require.NoError(t, err)
	assert.Equal(t, int64(2), again.Generation)
	bots, err := c.ClusterBotsAt(t.Context(), lab)
	require.NoError(t, err)
	assert.Len(t, bots, 1)
	require.NoError(t, c.RemoveFromClusterAt(t.Context(), lab, "mira"))

	require.NotEmpty(t, f.changes)
	for _, change := range f.changes {
		assert.Contains(t, change, "/v1/me/installations/garam-bot-connector/instances/lab1/declarations", change)
		assert.NotContains(t, change, "default-cluster", change)
	}
}
