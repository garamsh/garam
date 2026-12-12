package place_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func onClusterOf(t *testing.T, data, namespace string) (place.ClusterBot, declared.Bot) {
	t.Helper()
	daemon := serve(t)
	require.NoError(t, daemon.AddFile([]byte(data)))
	described, err := place.New(nil).Describe(t.Context(), "mira")
	require.NoError(t, err)
	got, err := described.OnCluster(namespace)
	require.NoError(t, err)
	var bot declared.Bot
	require.NoError(t, json.Unmarshal(got.Object, &bot))
	return got, bot
}

func TestOnCluster_DeclaresTheBotInThePersonsNamespaceWithWhoItIs(t *testing.T) {
	got, bot := onClusterOf(t, `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira","namespace":"default"},`+
		`"spec":{"persona":{"role":"Lead","soul":"Calm."},"agent":{"harness":"claude-code","model":"opus"},`+
		`"permissions":{"egress":[{"host":"github.com"}]}}}`, "user-117")

	assert.Equal(t, "Bot", bot.Kind)
	assert.Equal(t, "mira", bot.Name)
	assert.Equal(t, "user-117", bot.Namespace)
	assert.Equal(t, "Lead", bot.Spec.Persona.Role)
	assert.Equal(t, "Calm.", bot.Spec.Persona.Soul)
	assert.Equal(t, "opus", bot.Spec.Agent.Model)
	assert.Equal(t, []declared.EgressPermission{{Host: "github.com"}}, bot.Spec.Permissions.Egress)
	assert.Empty(t, got.NotHosted, "a bot with nothing of this PC's leaves nothing behind")
}

func TestOnCluster_SaysWhatAClusterCannotHostAndDoesNotSendIt(t *testing.T) {
	got, bot := onClusterOf(t, `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"mira","namespace":"default"},`+
		`"spec":{"persona":{"role":"Lead"},"agent":{"harness":"claude-code","accounts":["work"]},`+
		`"workspaces":[{"name":"home","template":{"class":"standard","lifetime":"Bot"}}],`+
		`"permissions":{"tools":[{"name":"hub"},{"name":"notes","server":"https://notes.example.com/mcp"}],`+
		`"secrets":["token/key"],"services":[{"name":"codehub","server":"https://hub.example.com","audience":"hub"}]}}}`, "user-117")

	assert.Equal(t, []string{
		place.NotHostedHub, place.NotHostedTools, place.NotHostedSecrets,
		place.NotHostedServices, place.NotHostedAccounts, place.NotHostedWorkspace,
	}, got.NotHosted)
	assert.Empty(t, bot.Spec.Permissions.Tools)
	assert.Empty(t, bot.Spec.Permissions.Secrets)
	assert.Empty(t, bot.Spec.Permissions.Services)
	assert.Empty(t, bot.Spec.Agent.Accounts)
	assert.Empty(t, bot.Spec.Workspaces)
}

func TestOnCluster_RefusesAnEmptyNamespaceAndLeavesTheBotOfThisPCAlone(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Lead")
	client := place.New(nil)
	described, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	_, err = described.OnCluster("")

	require.Error(t, err)
	after, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, described.Settings, after.Settings)
	assert.Equal(t, "default", rawBot(t, "mira").Namespace)
}
