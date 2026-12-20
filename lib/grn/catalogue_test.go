package grn

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryDeclaredTypeIsInTheCatalogue(t *testing.T) {
	for _, service := range Services() {
		types := Types(service)
		for name, info := range types {
			assert.True(t, catalogue[service][name], "%s/%s", service, name)
			assert.NotEmpty(t, info.Entity, "%s/%s names no entity type", service, name)
		}
	}
	// A service of garam names its types in GRNs; mvmd's manifest is an
	// outside service's, whose entities no GRN names (ADR-0348).
	for _, service := range []string{"iam", "codehub"} {
		require.NotEmpty(t, Types(service), service)
	}
	// Control: a service no manifest declares owns no type.
	assert.Empty(t, catalogue["billing"])
	assert.Empty(t, Types("billing"))
}

func TestActionsAreQualifiedByTheirService(t *testing.T) {
	actions := Actions()
	require.NotEmpty(t, actions)
	for _, action := range actions {
		service, _, found := strings.Cut(action.Name, ":")
		require.True(t, found, "%s names no service", action.Name)
		assert.True(t, slices.Contains(Services(), service), action.Name)
		assert.NotEmpty(t, action.Principals, action.Name)
		assert.NotEmpty(t, action.Resources, action.Name)
	}
}

// withCatalogue swaps the catalogue for the one given until the test
// ends, so a type of one name can sit under two services.
func withCatalogue(t *testing.T, held map[string]map[string]bool) {
	t.Helper()
	saved := catalogue
	catalogue = held
	t.Cleanup(func() { catalogue = saved })
}

// TestATypeUnderTwoServicesKeepsEachNamesOwnService holds one type name
// under two services (ADR-0142 §Consequences). Parse and String keep
// each name's own service, and New, which has no service to read the
// type from, leaves it empty. A String that renders the service from
// ownerOf, or a Validate that reads it from the type alone, fails here.
func TestATypeUnderTwoServicesKeepsEachNamesOwnService(t *testing.T) {
	withCatalogue(t, map[string]map[string]bool{
		"iam":     {"shared": true, "user": true},
		"codehub": {"shared": true},
	})
	for _, service := range []string{"iam", "codehub"} {
		input := "grn:acme/" + service + "/shared/x"
		g, err := Parse(input)
		require.NoError(t, err, input)
		assert.Equal(t, service, g.Service, input)
		assert.Equal(t, input, g.String())
	}

	assert.Empty(t, New("acme", "shared", "x").Service)
	assert.Error(t, New("acme", "shared", "x").Validate())
	assert.Equal(t, "grn:acme/codehub/shared/x", NewIn("acme", "codehub", "shared", "x").String())

	// Control: a type one service holds still names its service.
	assert.Equal(t, "iam", New("acme", "user", "x").Service)
	_, err := Parse("grn:acme/codehub/user/x")
	assert.ErrorIs(t, err, ErrUndeclared)
}
