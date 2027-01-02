package v1alpha1_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
)

func TestCheckEngines_RefusesEachItemThatDoesNotCheck(t *testing.T) {
	route := v1alpha1.EngineRoute{Name: "anthropic", Models: []string{"claude-sonnet"}}
	good := v1alpha1.Engine{Name: "adam", Routes: []v1alpha1.EngineRoute{route}}
	require.NoError(t, v1alpha1.CheckEngines([]v1alpha1.Engine{good, {Name: "claude-code", Skills: true}}),
		"control: two engines, each named once")

	many := make([]v1alpha1.Engine, v1alpha1.MaxEnginesPerReport+1)
	for i := range many {
		many[i] = v1alpha1.Engine{Name: "e" + strconv.Itoa(i)}
	}
	on := func(routes ...v1alpha1.EngineRoute) []v1alpha1.Engine {
		return []v1alpha1.Engine{{Name: "adam", Routes: routes}}
	}
	for name, engines := range map[string][]v1alpha1.Engine{
		"too many":              many,
		"no name":               {{Name: ""}},
		"a name in upper case":  {{Name: "Adam"}},
		"a name twice":          {good, good},
		"a route no DNS label":  on(v1alpha1.EngineRoute{Name: "a.b"}),
		"a route twice":         on(route, route),
		"an empty model's name": on(v1alpha1.EngineRoute{Name: "anthropic", Models: []string{""}}),
		"too many models": on(v1alpha1.EngineRoute{Name: "anthropic",
			Models: make([]string, v1alpha1.MaxModelsPerEngineRoute+1)}),
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, v1alpha1.CheckEngines(engines), v1alpha1.ErrEngines)
		})
	}
}

func TestEngine_KeepsRunningOnNoRouteApartFromRunningOnEvery(t *testing.T) {
	every, err := json.Marshal(v1alpha1.Engine{Name: "claude-code", Skills: true})
	require.NoError(t, err)
	none, err := json.Marshal(v1alpha1.Engine{Name: "adam", Routes: []v1alpha1.EngineRoute{}})
	require.NoError(t, err)

	assert.JSONEq(t, `{"name":"claude-code","skills":true}`, string(every))
	assert.JSONEq(t, `{"name":"adam","skills":false,"routes":[]}`, string(none))
}
