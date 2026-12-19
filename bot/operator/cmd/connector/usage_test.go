package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/operator/internal/usage"
)

func TestServiceAccounts_ReadsNamespacedServiceAccountsAndRefusesAnyOtherForm(t *testing.T) {
	got, err := serviceAccounts("usage-senders", " sluice/gateway, ,egress/sluice ")
	require.NoError(t, err)
	assert.Equal(t, []string{"sluice/gateway", "egress/sluice"}, got)
	none, err := serviceAccounts("usage-senders", "")
	require.NoError(t, err)
	assert.Empty(t, none)
	for _, bad := range []string{"gateway", "/gateway", "sluice/", "a/b/c"} {
		_, err := serviceAccounts("token-broker-senders", bad)
		assert.ErrorContains(t, err, "--token-broker-senders", bad)
	}
}

func TestBesideWith_ServesTheReceiverAtItsPathAndEverythingElseAsBefore(t *testing.T) {
	answer := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	h := besideWith(answer(http.StatusTeapot), usage.Path, answer(http.StatusAccepted))
	for path, want := range map[string]int{usage.Path: http.StatusAccepted, "/workspaces/v1alpha1/x": http.StatusTeapot} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		assert.Equal(t, want, rec.Code, path)
	}
	rec := httptest.NewRecorder()
	besideWith(nil, usage.Path, answer(http.StatusAccepted)).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/other", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code, "with nothing beside, any other path is not found")
}
