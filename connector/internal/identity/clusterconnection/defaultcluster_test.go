package clusterconnection_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/identity"
	"github.com/garamsh/garam/connector/internal/identity/clusterconnection"
)

func operatorClient(t *testing.T, handler http.HandlerFunc) *clusterconnection.Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client, err := clusterconnection.New(clusterconnection.Config{
		BaseURL: server.URL, RootPEM: encoded(server.Certificate().Raw)})
	require.NoError(t, err)
	return client
}

func TestInstances_ReadsAPageAfterTheCursorAsTheOperator(t *testing.T) {
	client := operatorClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/default-cluster/instances", r.URL.Path)
		assert.Equal(t, "grn:a/iam/instance/1", r.URL.Query().Get("after"))
		assert.Equal(t, "50", r.URL.Query().Get("limit"))
		assert.Equal(t, "Bearer operator-token", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"instances":[{"grn":"grn:b/iam/instance/2",` +
			`"orgGrn":"grn:b"}],"next":"grn:b/iam/instance/2"}`))
	})

	page, err := client.Instances(t.Context(), "operator-token",
		"grn:a/iam/instance/1", 50)

	require.NoError(t, err)
	assert.Equal(t, defaultcluster.InstancePage{
		Instances: []defaultcluster.Instance{{
			GRN: "grn:b/iam/instance/2", Org: "grn:b"}},
		Next: "grn:b/iam/instance/2"}, page)
}

func TestInstances_TellsARefusalFromAnUnauthorizedToken(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusUnauthorized: identity.ErrUnauthorized,
		http.StatusForbidden:    identity.ErrRefused,
	} {
		client := operatorClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		})

		_, err := client.Instances(t.Context(), "token", "", 10)

		assert.ErrorIs(t, err, want, "status %d", status)
	}
}

func TestInstances_RefusesAnInstanceThatNamesNoOrganization(t *testing.T) {
	client := operatorClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"instances":[{"grn":"grn:b/iam/instance/2"}]}`))
	})

	_, err := client.Instances(t.Context(), "token", "", 10)

	assert.ErrorIs(t, err, identity.ErrUnanswered)
}

func TestRegistrationToken_PostsTheInstanceAsOnePathSegment(t *testing.T) {
	client := operatorClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/default-cluster/instances/grn:b%2Fiam%2Finstance%2F2"+
			"/registration-token", r.URL.EscapedPath())
		assert.Equal(t, "Bearer operator-token", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"instance":{"grn":"x","orgGrn":"y"},` +
			`"registrationToken":"one-time","expiresAt":"2026-12-13T00:00:00Z"}`))
	})

	token, err := client.RegistrationToken(t.Context(), "operator-token",
		defaultcluster.Instance{GRN: "grn:b/iam/instance/2", Org: "grn:b"})

	require.NoError(t, err)
	assert.Equal(t, identity.RegistrationToken("one-time"), token)
}

func TestRegistrationToken_AnswersAnInstanceThatIsNotDefaultAsRefused(t *testing.T) {
	client := operatorClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	_, err := client.RegistrationToken(t.Context(), "token",
		defaultcluster.Instance{GRN: "grn:b/iam/instance/2"})

	assert.ErrorIs(t, err, identity.ErrRefused)
}
