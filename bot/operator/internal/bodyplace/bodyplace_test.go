package bodyplace_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/bodyplace"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const routes = `[{"modelProvider":"second","secret":"key-second","egressPolicy":"model-2","host":"second.example:443",
"maxTaskMicroUSD":3000000,"models":[
{"name":"model-a","windowTokens":200000,"maxAnswerTokens":8000,"price":{"input":3000000,"output":15000000}},
{"name":"model-b","windowTokens":100000,"maxAnswerTokens":4000,"price":{"input":1,"output":2}}]}]`

var (
	release = workspaceaccess.Release{Namespace: "garam-system", Name: garam}
	bot     = workspaceaccess.Bot{Namespace: "bots", Name: "mira"}
)

const (
	uid         = "uid-mira"
	garam       = "garam"
	providerAPI = "anthropic"
	// routed is the ModelProvider the chart gives a route, and unlisted a model no route lists.
	routed   = "second"
	unlisted = "model-c"
)

type fake struct {
	declared  workspaceaccess.Declared
	providers []connection.Route
	endpoint  string
	labels    map[string]string
}

func (f *fake) Get(context.Context, workspace.Name) (workspace.Workspace, error) {
	return workspace.Workspace{Spec: workspace.Spec{Labels: f.labels}}, nil
}

func (f *fake) Served(context.Context, string) (bool, error) { return true, nil }

func (f *fake) Bot(context.Context, workspaceaccess.Bot) (workspaceaccess.Declared, bool, error) {
	return f.declared, true, nil
}

func (f *fake) Routes(context.Context) ([]connection.Route, error) { return f.providers, nil }

// served is a Bot whose workspace is name, with one ModelProvider that has a route and one that has none.
func served(t *testing.T) (*fake, workspace.Name, *bodyplace.Bodies) {
	t.Helper()
	name, labels := workspaceaccess.WorkspaceOf(release, bot, uid, "main")
	llm := func(name string, allowed ...string) connection.Route {
		return connection.Route{Name: name, LLM: &connection.RouteLLM{Provider: providerAPI, AllowedModels: allowed}}
	}
	f := &fake{
		declared:  workspaceaccess.Declared{UID: uid, PaidKeys: true},
		providers: []connection.Route{llm("first", "model-a"), llm(routed, "model-b", "model-a", unlisted)},
		endpoint:  "https://node.example:8443",
		labels:    labels,
	}
	parsed, err := bodyplace.ParseRoutes(routes)
	require.NoError(t, err)
	bodies, err := bodyplace.New(bodyplace.Config{
		Release: release, Computers: f, Bots: f, Providers: f, Routes: parsed, ComputerNamespace: "sandboxes",
		Endpoint: func(context.Context, string) (string, bool, error) { return f.endpoint, f.endpoint != "", nil },
		Tools: func(context.Context, workspaceaccess.Bot, string) ([]access.Tool, error) {
			return []access.Tool{{Name: garam, URL: "https://tools.example/garam"}}, nil
		},
	})
	require.NoError(t, err)

	return f, workspace.Name(name), bodies
}

// The route is the first account's that has one, and its models are those both it and its ModelProvider name.
func TestBodies_SaysTheBodyOfABot(t *testing.T) {
	_, name, bodies := served(t)

	body, err := bodies.Body(t.Context(), name)

	require.NoError(t, err)
	assert.Equal(t, bodyworkspace.Body{
		Route: routed, MaxTaskMicroUSD: 3000000,
		Models: []bodyworkspace.Model{
			{Provider: providerAPI, Name: "model-a", WindowTokens: 200000, MaxAnswerTokens: 8000,
				Price: &bodyworkspace.Price{Input: 3000000, Output: 15000000}},
			{Provider: providerAPI, Name: "model-b", WindowTokens: 100000, MaxAnswerTokens: 4000,
				Price: &bodyworkspace.Price{Input: 1, Output: 2}},
		},
		Computer: bodyworkspace.Computer{URL: "https://node.example:8443", Namespace: "sandboxes"},
		Tools:    []bodyworkspace.Tool{{Name: garam, URL: "https://tools.example/garam"}},
	}, body)
}

func TestBodies_MakesNoBodyItWouldGuessAt(t *testing.T) {
	for what, c := range map[string]struct {
		change func(*fake)
		why    string
	}{
		"no paid key":       {func(f *fake) { f.declared.PaidKeys = false }, "paid key"},
		"no account routed": {func(f *fake) { f.declared.Accounts = []string{"first"} }, "no account with a model route"},
		"a model the route lists not": {
			func(f *fake) { f.declared.Model = unlisted }, "not one the model route lists"},
		"no model allowed": {
			func(f *fake) { f.providers[1].LLM.AllowedModels = []string{unlisted} }, "lists no model"},
		"no node API":          {func(f *fake) { f.endpoint = "" }, "no node API yet"},
		"another Bot's by now": {func(f *fake) { f.declared.UID = "uid-other" }, "gone or is not garam's"},
		"not garam's":          {func(f *fake) { f.declared.NotFromGaram = true }, "gone or is not garam's"},
	} {
		t.Run(what, func(t *testing.T) {
			f, name, bodies := served(t)
			c.change(f)

			_, err := bodies.Body(t.Context(), name)

			var unmet *bodyworkspace.UnmetError
			require.ErrorAs(t, err, &unmet)
			assert.Contains(t, unmet.Why, c.why)
		})
	}
}

// A workspace whose labels do not name the Bot it was named from is nobody's.
func TestBodies_RefusesAWorkspaceOfNoBotOfTheRelease(t *testing.T) {
	f, name, bodies := served(t)
	f.labels[workspaceaccess.LabelBotName] = "other"

	_, err := bodies.Body(t.Context(), name)

	require.ErrorContains(t, err, "none of this release's Bots'")
}

func TestParseRoutes_RefusesWhatItWouldGuessAt(t *testing.T) {
	const head = `[{"modelProvider":"p","secret":"s","egressPolicy":"e","host":"h:443",`
	model := func(fields string) string { return head + `"models":[{` + fields + `}]}]` }
	route := strings.Trim(model(`"name":"m","windowTokens":2,"maxAnswerTokens":1`), "[]")
	for what, text := range map[string]string{
		"not JSON":                 `x`,
		"an unknown field":         head + `"other":1,"models":[{"name":"m","windowTokens":2,"maxAnswerTokens":1}]}]`,
		"no model":                 head + `"models":[]}]`,
		"no window":                model(`"name":"m","maxAnswerTokens":1`),
		"an answer of the window":  model(`"name":"m","windowTokens":2,"maxAnswerTokens":2`),
		"a limit without a price":  head + `"maxTaskMicroUSD":1,"models":[{"name":"m","windowTokens":2,"maxAnswerTokens":1}]}]`,
		"two routes of a provider": `[` + route + `,` + route + `]`,
	} {
		t.Run(what, func(t *testing.T) {
			_, err := bodyplace.ParseRoutes(text)

			assert.Error(t, err)
		})
	}
}

func TestBodies_SaysWhetherABotLeavesItsBody(t *testing.T) {
	f, name, bodies := served(t)
	for harness, leaving := range map[string]bool{"adam": false, "claude-code": true} {
		f.declared.Harness = harness

		got, err := bodies.Leaving(t.Context(), name)

		require.NoError(t, err)
		assert.Equal(t, leaving, got, harness)
	}
}

func TestServedListsTheRoutesABodyIsMadeOnAndNoOther(t *testing.T) {
	f, name, bodies := served(t)
	// A ModelProvider without an LLM, and one the chart gives no route.
	f.providers = append(f.providers, connection.Route{Name: "api"})

	routes, sample, err := bodies.Served(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []connection.EngineRoute{{Name: routed, Models: []string{"model-a", "model-b"}}}, routes)
	assert.Equal(t, routed, sample.Route)
	// What is listed is what a Bot's body is given, and what is not listed is refused.
	f.declared.Accounts = []string{routed}
	body, err := bodies.Body(t.Context(), name)
	require.NoError(t, err)
	assert.Equal(t, sample.Models, body.Models)
	f.declared.Accounts = []string{"first"}
	_, err = bodies.Body(t.Context(), name)
	assert.Error(t, err)

	// A route whose models its ModelProvider does not allow is not listed.
	f.providers[1].LLM.AllowedModels = []string{unlisted}
	routes, _, err = bodies.Served(t.Context())
	require.NoError(t, err)
	assert.Empty(t, routes)
}
