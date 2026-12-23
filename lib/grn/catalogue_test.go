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
	// A service of garam names its types in GRNs; the sandbox service's
	// manifest is an outside service's, whose entities no GRN names
	// (ADR-0348).
	for _, service := range []string{"iam", "codehub"} {
		require.NotEmpty(t, Types(service), service)
	}
	// Control: a service no manifest declares owns no type.
	assert.Empty(t, catalogue["billing"])
	assert.Empty(t, Types("billing"))
}

// A seat's address is a name, and nothing a manifest says anything of.
func TestASeatIsANameWithNoEntity(t *testing.T) {
	g, err := Parse("grn:acme/iam/seat/5f60710a1b2c3d4e")
	require.NoError(t, err)
	assert.Equal(t, New("acme", "seat", "5f60710a1b2c3d4e"), g)
	assert.NotContains(t, Types("iam"), "seat")
	_, err = Parse("grn:acme/codehub/seat/5f60710a1b2c3d4e")
	assert.ErrorIs(t, err, ErrUndeclared)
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

// TestTheSandboxServiceIsTheOnlyNameOfTheSandboxActions holds ADR-0352:
// the actions of a sandbox executor sit under the service `sandbox`
// with the Cedar types `Sandbox::Caller` and `Sandbox::Sandbox`, and no
// action keeps the executor's own name.
func TestTheSandboxServiceIsTheOnlyNameOfTheSandboxActions(t *testing.T) {
	assert.Contains(t, Services(), "sandbox")
	assert.NotContains(t, Services(), "mvmd")
	var found []string
	for _, action := range Actions() {
		assert.False(t, strings.HasPrefix(action.Name, "mvmd:"), action.Name)
		if !strings.HasPrefix(action.Name, "sandbox:") {
			continue
		}
		found = append(found, action.Name)
		assert.Equal(t, []string{"Sandbox::Caller"}, action.Principals, action.Name)
		assert.Equal(t, []string{"Sandbox::Sandbox"}, action.Resources, action.Name)
	}
	assert.Contains(t, found, "sandbox:sandbox.exec")
	assert.Len(t, found, 10)
}
