package v1alpha1_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func route(name string) connection.Route {
	return connection.Route{Name: name, Hosts: []string{"api.anthropic.com"},
		LLM:   &connection.RouteLLM{Provider: "anthropic", AllowedModels: []string{"claude-sonnet"}},
		Ready: connection.RouteReady{Status: connection.RouteReadyFalse, Reason: "KeyMissing"}}
}

func TestCheckRoutes_RefusesAnItemThatDoesNotCheckAndMoreThanTheBound(t *testing.T) {
	for name, routes := range map[string][]connection.Route{
		"no name":               {route("")},
		"a name of upper case":  {route("Anthropic")},
		"a name over 63":        {route(fmt.Sprintf("a%063d", 0))},
		"a name twice":          {route("anthropic"), route("anthropic")},
		"no ready status":       {func() connection.Route { r := route("anthropic"); r.Ready.Status = ""; return r }()},
		"an unknown status":     {func() connection.Route { r := route("anthropic"); r.Ready.Status = "Yes"; return r }()},
		"a lower case status":   {func() connection.Route { r := route("anthropic"); r.Ready.Status = "true"; return r }()},
		"a name with a dot":     {route("anthropic.prod")},
		"a name led by -":       {route("-anthropic")},
		"a name ending in -":    {route("anthropic-")},
		"a name with an _":      {route("anthropic_prod")},
		"a name with a space":   {route("anthropic prod")},
		"a name with a slash":   {route("anthropic/prod")},
		"a name with a colon":   {route("anthropic:prod")},
		"a name of one hyphen":  {route("-")},
		"a name of a single _":  {route("_")},
		"a name of upper and -": {route("A-b")},
	} {
		assert.ErrorIs(t, connection.CheckRoutes(routes), connection.ErrRoutes, name)
	}
	over := make([]connection.Route, connection.MaxRoutesPerReport+1)
	for i := range over {
		over[i] = route(fmt.Sprintf("r%d", i))
	}
	assert.ErrorIs(t, connection.CheckRoutes(over), connection.ErrRoutes, "more than 1000 items")

	unknown := route("openai")
	unknown.LLM, unknown.Ready = nil, connection.RouteReady{Status: connection.RouteReadyUnknown}
	assert.NoError(t, connection.CheckRoutes([]connection.Route{route("anthropic"), route(fmt.Sprintf("a%062d", 0)),
		unknown, route("a")}), "control: names that are DNS labels, each once, and each status")
	assert.NoError(t, connection.CheckRoutes(over[:connection.MaxRoutesPerReport]), "control: 1000 items")
}
