package kubeapi_test

import (
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/defaultcluster/kubeapi"
)

// api answers the paths of one namespace the way the API server does.
type api struct {
	mu       sync.Mutex
	requests []string
	bodies   map[string]string
	status   map[string]int
	answers  map[string]string
}

func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := r.Method + " " + r.URL.Path
	body, _ := io.ReadAll(r.Body)
	a.requests = append(a.requests, key+" auth="+r.Header.Get("Authorization")+
		" type="+r.Header.Get("Content-Type")+" query="+r.URL.RawQuery)
	a.bodies[key] = string(body)
	code := http.StatusOK
	if c, ok := a.status[key]; ok {
		code = c
	}
	w.WriteHeader(code)
	_, _ = io.WriteString(w, a.answers[key])
}

func client(t *testing.T, fake *api) *kubeapi.Client {
	t.Helper()
	server := httptest.NewTLSServer(fake)
	t.Cleanup(server.Close)
	root := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	c, err := kubeapi.New(server.URL, root, func() (string, error) { return "sa-token", nil })
	require.NoError(t, err)
	return c
}

func newAPI() *api {
	return &api{bodies: map[string]string{}, status: map[string]int{}, answers: map[string]string{}}
}

func TestClient_MakesTheNamespaceOnceForItsOrganization(t *testing.T) {
	fake := newAPI()
	fake.status["GET /api/v1/namespaces/org-a"] = http.StatusNotFound
	fake.status["POST /api/v1/namespaces"] = http.StatusCreated
	c := client(t, fake)

	require.NoError(t, c.EnsureNamespace(t.Context(), "org-a", "grn:a"))

	assert.Contains(t, fake.bodies["POST /api/v1/namespaces"], `"garam.sh/organization":"grn:a"`)
	assert.Contains(t, fake.requests[0], "auth=Bearer sa-token")
}

func TestClient_RefusesANamespaceAnotherOrganizationHolds(t *testing.T) {
	fake := newAPI()
	fake.answers["GET /api/v1/namespaces/org-a"] = `{"metadata":{"annotations":{"garam.sh/organization":"grn:other"}}}`
	c := client(t, fake)

	err := c.EnsureNamespace(t.Context(), "org-a", "grn:a")

	assert.ErrorIs(t, err, defaultcluster.ErrNamespaceHeld)
	assert.Len(t, fake.requests, 1, "nothing is written")
}

func TestClient_ANamespaceAnnotatedInEitherFormOfTheOrganizationIsItsOwn(t *testing.T) {
	for _, held := range []string{"grn:a", "grn:root/iam/org/a"} {
		fake := newAPI()
		fake.answers["GET /api/v1/namespaces/org-a"] = `{"metadata":{"annotations":{"garam.sh/organization":"` + held + `"}}}`
		c := client(t, fake)

		require.NoError(t, c.EnsureNamespace(t.Context(), "org-a", "grn:root/iam/org/a"), held)
		require.NoError(t, c.EnsureNamespace(t.Context(), "org-a", "grn:a"), held)
	}
}

func TestClient_AppliesTheObjectByServerSideApply(t *testing.T) {
	fake := newAPI()
	c := client(t, fake)

	require.NoError(t, c.Put(t.Context(), "org-a", "Bot", "x", []byte(`{"kind":"Bot"}`)))

	assert.Equal(t, `{"kind":"Bot"}`,
		fake.bodies["PATCH /apis/bot.garam.sh/v1alpha1/namespaces/org-a/bots/x"])
	assert.Contains(t, fake.requests[0], "type=application/apply-patch+yaml")
	assert.Contains(t, fake.requests[0], "fieldManager=garam-default-connector&force=true")
}

func TestClient_DeletesWhatIsGoneAsDeleted(t *testing.T) {
	fake := newAPI()
	fake.status["DELETE /apis/bot.garam.sh/v1alpha1/namespaces/org-a/bots/x"] = http.StatusNotFound
	c := client(t, fake)

	assert.NoError(t, c.Delete(t.Context(), "org-a", "Bot", "x"))
	assert.Error(t, c.Delete(t.Context(), "org-a", "Pod", "x"))
}

func TestClient_ListsTheDeclaredKindsWithTheirMarkers(t *testing.T) {
	fake := newAPI()
	fake.answers["GET /apis/bot.garam.sh/v1alpha1/namespaces/org-a/bots"] = mustJSON(t, map[string]any{
		"items": []map[string]any{{"metadata": map[string]any{
			"name": "x", "uid": "u", "generation": 4,
			"labels": map[string]string{"bot.garam.sh/managed-by": "garam"},
			"annotations": map[string]string{"garam.sh/cluster": "grn:a/iam/instance/1",
				"bot.garam.sh/source": "grn:a/iam/bot/id-1", "bot.garam.sh/source-generation": "4"}},
			"status": map[string]any{"phase": "Ready"}}}})
	fake.answers["GET /apis/bot.garam.sh/v1alpha1/namespaces/org-a/workspaces"] = `{"items":[]}`
	fake.answers["GET /apis/bot.garam.sh/v1alpha1/namespaces/org-a/workspaceclasses"] = `{"items":[]}`
	fake.answers["GET /apis/bot.garam.sh/v1alpha1/namespaces/org-a/botpools"] = `{"items":[]}`
	c := client(t, fake)

	stored, err := c.List(t.Context(), "org-a")

	require.NoError(t, err)
	require.Len(t, stored, 1)
	assert.Equal(t, "Bot", stored[0].Kind)
	assert.Equal(t, "id-1", stored[0].DeclarationID)
	assert.Equal(t, "grn:a/iam/instance/1", stored[0].Cluster)
	assert.EqualValues(t, 4, stored[0].Generation)
	assert.JSONEq(t, `{"phase":"Ready"}`, string(stored[0].Status))
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

const claimPath = "/apis/coordination.k8s.io/v1/namespaces/org-a/leases"

func TestClient_ClaimsTheNamespaceForTheRelease(t *testing.T) {
	fake := newAPI()
	fake.status["GET "+claimPath+"/garam-connector-claim"] = http.StatusNotFound
	fake.status["POST "+claimPath] = http.StatusCreated
	c := client(t, fake)

	require.NoError(t, c.EnsureClaim(t.Context(), "org-a", "garam-system/garam"))

	var lease struct {
		Kind     string
		Metadata struct{ Name, Namespace string }
		Spec     struct{ HolderIdentity string }
	}
	require.NoError(t, json.Unmarshal([]byte(fake.bodies["POST "+claimPath]), &lease))
	assert.Equal(t, "Lease", lease.Kind)
	assert.Equal(t, "garam-connector-claim", lease.Metadata.Name)
	assert.Equal(t, "org-a", lease.Metadata.Namespace)
	assert.Equal(t, "garam-system/garam", lease.Spec.HolderIdentity)
}

func TestClient_KeepsTheClaimItMadeAndRefusesAnotherReleases(t *testing.T) {
	for holder, held := range map[string]bool{"garam-system/garam": false, "other-system/garam": true} {
		t.Run(holder, func(t *testing.T) {
			fake := newAPI()
			fake.answers["GET "+claimPath+"/garam-connector-claim"] = `{"spec":{"holderIdentity":"` + holder + `"}}`
			c := client(t, fake)

			err := c.EnsureClaim(t.Context(), "org-a", "garam-system/garam")

			if held {
				assert.ErrorIs(t, err, defaultcluster.ErrNamespaceHeld)
			} else {
				assert.NoError(t, err)
			}
			assert.Len(t, fake.requests, 1, "a claim already made is never written")
		})
	}
}

const definitionsPath = "/apis/apiextensions.k8s.io/v1/customresourcedefinitions/"

func TestClient_ReadsEachDeclaredKindsDefinitionReleaseAndLeavesOutOneItMayNotRead(t *testing.T) {
	fake := newAPI()
	for name, release := range map[string]string{"bots": "0.15.0", "workspaces": "0.14.0", "botpools": ""} {
		annotations := map[string]string{}
		if release != "" {
			annotations["bot.garam.sh/spec-release.v1alpha1"] = release
		}
		fake.answers["GET "+definitionsPath+name+".bot.garam.sh"] = mustJSON(t,
			map[string]any{"metadata": map[string]any{"annotations": annotations}})
	}
	fake.status["GET "+definitionsPath+"workspaceclasses.bot.garam.sh"] = http.StatusForbidden
	c := client(t, fake)

	releases, err := c.DefinitionReleases(t.Context())

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Bot": "0.15.0", "Workspace": "0.14.0", "BotPool": ""}, releases)
}

func TestClient_FailsADefinitionsReadTheAPIServerDidNotAnswer(t *testing.T) {
	fake := newAPI()
	fake.status["GET "+definitionsPath+"bots.bot.garam.sh"] = http.StatusServiceUnavailable
	c := client(t, fake)

	_, err := c.DefinitionReleases(t.Context())

	assert.Error(t, err)
}
