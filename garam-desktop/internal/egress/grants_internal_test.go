package egress

import (
	"slices"
	"testing"

	"github.com/garamsh/sluice/egressapi"
	"github.com/stretchr/testify/assert"
)

// A secret that comes to be held to a header, or to another path, is not
// one a gateway with the copy from before may go on with.
func TestGrantsOf_TakesACopyPutInMoreWidelyForMoreThanIsGranted(t *testing.T) {
	grants := func(s egressapi.Secret) []string {
		s.SecretRef = egressapi.SecretRef{Caller: Caller, Name: "cloud"}
		s.Hosts = []string{"cloud.invalid"}
		return grantsOf(egressapi.Table{Secrets: []egressapi.Secret{s}, Workspaces: []egressapi.Workspace{
			{ID: "ann", Bindings: []egressapi.Binding{{Secret: s.SecretRef}}}}})
	}
	bearer := &egressapi.Header{Name: "Authorization", Scheme: "Bearer"}
	anywhere := grants(egressapi.Secret{Anywhere: true})
	held := grants(egressapi.Secret{Header: bearer, PathPrefix: "/model/"})
	elsewhere := grants(egressapi.Secret{Header: bearer, PathPrefix: "/other/"})
	within := func(had, kept []string) bool {
		return !slices.ContainsFunc(had, func(g string) bool { return !among(kept)(g) })
	}

	assert.True(t, within(held, held), "control: the same copy is kept")
	assert.False(t, within(anywhere, held))
	assert.False(t, within(held, elsewhere))
}
