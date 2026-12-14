package defaultcluster_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector"
	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/defaultcluster/clustertest"
	"github.com/garamsh/garam/lib/grn"
)

const plans = `{
  "workspaceProvider": "mvmd",
  "defaultPlan": "free",
  "plans": {
    "free": {"concurrentBots": 1, "cpu": "1", "memory": "2Gi", "disk": "10Gi"},
    "team": {"concurrentBots": 3, "cpu": "2", "memory": "4Gi", "disk": "20Gi"}
  },
  "organizations": {"grn:b": "team"}
}`

// managerRelease is the connector chart's release whose manager hosts the default cluster's bots.
const managerRelease = "garam-system/garam"

func limits(t *testing.T) connector.Limits {
	t.Helper()
	l, err := connector.ParseLimits(strings.NewReader(plans))
	require.NoError(t, err)
	return l
}

func object(t *testing.T, kind, namespace, name string, spec map[string]any) json.RawMessage {
	t.Helper()
	if spec == nil {
		spec = map[string]any{"persona": map[string]any{"role": "r"},
			"agent": map[string]any{"harness": "claude-code"}}
	}
	encoded, err := json.Marshal(map[string]any{
		"apiVersion": "bot.garam.sh/v1alpha1", "kind": kind,
		"metadata": map[string]any{"namespace": namespace, "name": name},
		"spec":     spec})
	require.NoError(t, err)
	return encoded
}

func change(id string, object json.RawMessage) declaration.Change {
	return declaration.Change{Op: declaration.OpApply, ID: id, Generation: 1, Object: object}
}

func apply(t *testing.T, applier defaultcluster.Applier, instance defaultcluster.Instance,
	id string, object json.RawMessage) declaration.Outcome {
	t.Helper()
	outcome, err := applier.Apply(t.Context(), instance, change(id, object))
	require.NoError(t, err)
	return outcome
}

func TestContained_EachOrganizationAppliesOnlyInItsNamespaceAndReportsOnlyItsObjects(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

	assert.Equal(t, declaration.Applied,
		apply(t, applier, a, "id-a", object(t, "Bot", "org-a", "bot", nil)).Result)
	assert.Equal(t, declaration.Applied,
		apply(t, applier, b, "id-b", object(t, "Bot", "org-b", "bot", nil)).Result)

	assert.ElementsMatch(t, []string{"org-a", "org-b"}, kube.Namespaces())
	assert.Equal(t, 1, kube.Count("org-a", "Bot"))
	assert.Equal(t, 1, kube.Count("org-b", "Bot"))
	for _, instance := range []defaultcluster.Instance{a, b} {
		seen, err := applier.Observe(t.Context(), instance)
		require.NoError(t, err)
		namespace, _ := defaultcluster.NamespaceOf(instance.Org)
		assert.Equal(t, []string{namespace}, seen.Namespaces)
		require.Len(t, seen.Objects, 1)
		assert.Equal(t, namespace, seen.Objects[0].Namespace)
		assert.Equal(t, instance.GRN, seen.Objects[0].Cluster)
		assert.Equal(t, "garam", seen.Objects[0].Owner)
	}
}

func TestContained_APersonAppliesOnlyInTheirOwnNamespaceUnderThePersonalPlan(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	ada := defaultcluster.Instance{GRN: "grn:user-ada/iam/instance/1", Org: "grn:root/iam/user/ada"}

	assert.Equal(t, declaration.Applied,
		apply(t, applier, ada, "id", object(t, "Bot", "user-ada", "bot", nil)).Result)
	assert.Equal(t, 1, kube.Count("user-ada", "Bot"))
	refused := apply(t, applier, ada, "id2", object(t, "Bot", "user-ada", "second", nil))
	assert.Equal(t, declaration.Refused, refused.Result, "the free plan admits one bot")
	conflict := apply(t, applier, ada, "id3", object(t, "Bot", "org-a", "other", nil))
	assert.Equal(t, declaration.Conflict, conflict.Result)
	assert.Contains(t, conflict.Message, `"user-ada"`)
	seen, err := applier.Observe(t.Context(), ada)
	require.NoError(t, err)
	assert.Equal(t, []string{"user-ada"}, seen.Namespaces)
}

func TestContained_NeitherOrganizationTouchesTheOthersNamespace(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	apply(t, applier, b, "id-b", object(t, "Bot", "org-b", "bot", nil))
	before := len(kube.Calls())

	outcome := apply(t, applier, a, "id-a", object(t, "Bot", "org-b", "other", nil))

	assert.Equal(t, declaration.Conflict, outcome.Result)
	assert.Contains(t, outcome.Message, `"org-b"`)
	assert.Equal(t, 1, kube.Count("org-b", "Bot"))
	assert.Empty(t, kube.Calls()[before:], "the refusal reads and writes nothing")
	require.NoError(t, applier.Delete(t.Context(), a, "id-b"))
	assert.Equal(t, 1, kube.Count("org-b", "Bot"), "a does not take back b's object")
}

func TestContained_TheQuotaHoldsThePlansCapAndItsStorage(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

	apply(t, applier, a, "id-a", object(t, "Bot", "org-a", "bot", nil))
	apply(t, applier, b, "id-b", object(t, "Bot", "org-b", "bot", nil))

	value := func(org, name string) int64 {
		quantity := kube.Quota(org)[name]
		return quantity.Value()
	}
	assert.EqualValues(t, 1, value("org-a", "count/bots.bot.garam.sh"))
	assert.EqualValues(t, 10<<30, value("org-a", "requests.storage"))
	assert.EqualValues(t, 3, value("org-b", "count/bots.bot.garam.sh"))
	assert.EqualValues(t, 3*20<<30, value("org-b", "requests.storage"))
}

func TestContained_EachBotCarriesTheMachineSizeOfItsOrganizationsPlanWhateverItsDeclarationAsks(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	asked := object(t, "Bot", "org-b", "bot", nil)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(asked, &parsed))
	parsed["metadata"].(map[string]any)["annotations"] = map[string]any{
		"bot.garam.sh/machine-memory": "64Gi", "keep": "this"}
	asked, err := json.Marshal(parsed)
	require.NoError(t, err)

	apply(t, applier, a, "id-a", object(t, "Bot", "org-a", "bot", nil))
	apply(t, applier, b, "id-b", asked)

	assert.Equal(t, "1", kube.Annotations("org-a", "Bot", "bot")["bot.garam.sh/machine-cpu"])
	assert.Equal(t, "2Gi", kube.Annotations("org-a", "Bot", "bot")["bot.garam.sh/machine-memory"])
	assert.Equal(t, "10Gi", kube.Annotations("org-a", "Bot", "bot")["bot.garam.sh/machine-disk"])
	team := kube.Annotations("org-b", "Bot", "bot")
	assert.Equal(t, "2", team["bot.garam.sh/machine-cpu"])
	assert.Equal(t, "4Gi", team["bot.garam.sh/machine-memory"], "the plan's size replaces what the declaration asked")
	assert.Equal(t, "20Gi", team["bot.garam.sh/machine-disk"])
	assert.Equal(t, "this", team["keep"], "another annotation is kept")
}

func TestContained_ABotPastTheCapIsRefusedAndTheOthersKeepRunning(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	require.Equal(t, declaration.Applied,
		apply(t, applier, a, "id-1", object(t, "Bot", "org-a", "first", nil)).Result)

	outcome := apply(t, applier, a, "id-2", object(t, "Bot", "org-a", "second", nil))

	assert.Equal(t, declaration.Refused, outcome.Result)
	assert.Contains(t, outcome.Message, "1 concurrent bots")
	assert.Equal(t, declaration.ReasonConcurrentBotCap, outcome.Reason, "garam acts on the reason, not the message")
	assert.Equal(t, 1, kube.Count("org-a", "Bot"))
	again := apply(t, applier, a, "id-1", object(t, "Bot", "org-a", "first", nil))
	assert.Equal(t, declaration.Applied, again.Result, "the bot already held is changed, not counted twice")
}

func TestContained_TheQuotaRefusesAlongWhereTheConnectorsCheckIsOff(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease).WithoutCountCheck()
	require.Equal(t, declaration.Applied,
		apply(t, applier, a, "id-1", object(t, "Bot", "org-a", "first", nil)).Result)

	outcome := apply(t, applier, a, "id-2", object(t, "Bot", "org-a", "second", nil))

	assert.Equal(t, declaration.Refused, outcome.Result)
	assert.Contains(t, outcome.Message, "quota refuses")
	assert.Equal(t, declaration.ReasonConcurrentBotCap, outcome.Reason)
	assert.Equal(t, 1, kube.Count("org-a", "Bot"))
	assert.Equal(t, declaration.Applied,
		apply(t, applier, b, "id-3", object(t, "Bot", "org-b", "bot", nil)).Result,
		"another organization is not held by it")
}

func TestContained_RefusesWhereNoMachineCanHostTheBot(t *testing.T) {
	for name, declared := range map[string]json.RawMessage{
		"a pool": object(t, "BotPool", "org-a", "pool", map[string]any{"maxBotsPerPod": 1}),
		"a bot in a pool": object(t, "Bot", "org-a", "bot", map[string]any{"pool": "p",
			"persona": map[string]any{"role": "r"},
			"agent":   map[string]any{"harness": "claude-code"}}),
		"another provider class": object(t, "WorkspaceClass", "org-a", "c", map[string]any{"provider": "container", "resources": map[string]any{
			"cpu": "1", "memory": "1Gi", "disk": "1Gi"}}),
	} {
		t.Run(name, func(t *testing.T) {
			kube := clustertest.New()
			applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

			outcome := apply(t, applier, a, "id", declared)

			assert.Equal(t, declaration.Refused, outcome.Result, outcome.Message)
			assert.Zero(t, kube.Count("org-a", "Bot")+kube.Count("org-a", "BotPool")+
				kube.Count("org-a", "WorkspaceClass"), "nothing runs it")
		})
	}
}

func TestContained_InvalidAndHeldNamespacesAreReportedNotApplied(t *testing.T) {
	kube := clustertest.New()
	kube.Seed("org-a", "grn:someone-else", "Bot", "theirs")
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

	held := apply(t, applier, a, "id", object(t, "Bot", "org-a", "bot", nil))
	odd := apply(t, applier, defaultcluster.Instance{GRN: "grn:X/iam/instance/1", Org: "grn:X"},
		"id", object(t, "Bot", "org-x", "bot", nil))
	malformed := apply(t, applier, b, "id", json.RawMessage(`{"kind":"Bot"}`))

	assert.Equal(t, declaration.Conflict, held.Result)
	assert.Equal(t, declaration.Invalid, odd.Result)
	assert.Equal(t, declaration.Invalid, malformed.Result)
	assert.Equal(t, 1, kube.Count("org-a", "Bot"), "only the other organization's seed")
}

func TestContained_DeleteTakesBackWhatTheDeclarationMade(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	for i := range 2 {
		apply(t, applier, b, "id-"+strconv.Itoa(i), object(t, "Bot", "org-b", "bot-"+strconv.Itoa(i), nil))
	}

	require.NoError(t, applier.Delete(t.Context(), b, "id-0"))

	assert.Equal(t, 1, kube.Count("org-b", "Bot"))
	require.NoError(t, applier.Delete(t.Context(), a, "id-1"))
	assert.Equal(t, 1, kube.Count("org-b", "Bot"), "an instance takes back only its own")
}

func TestNamespaceOf(t *testing.T) {
	name, err := defaultcluster.NamespaceOf("grn:acme-1")
	require.NoError(t, err)
	assert.Equal(t, "org-acme-1", name)
	for _, org := range []string{"", "acme", "grn:", "grn:Acme", "grn:-a",
		"grn:" + string(make([]byte, 80))} {
		_, err := defaultcluster.NamespaceOf(org)
		assert.Error(t, err, org)
	}
}

// TestContained_TheOrganizationAsThePlatformNamesItIsTheSameOrganization
// feeds the connector the form the platform answers `orgGrn` in
// (grn.Org, `grn:root/iam/org/b`) and reads it as the short `grn:b`:
// the namespace, and the plan the limits file keys by either form.
func TestContained_TheOrganizationAsThePlatformNamesItIsTheSameOrganization(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)
	platform := defaultcluster.Instance{GRN: instanceB, Org: grn.Org("b").String()}

	assert.Equal(t, declaration.Applied,
		apply(t, applier, platform, "id-b", object(t, "Bot", "org-b", "bot", nil)).Result)

	assert.Equal(t, 1, kube.Count("org-b", "Bot"))
	quantity := kube.Quota("org-b")["count/bots.bot.garam.sh"]
	assert.EqualValues(t, 3, quantity.Value(), "the plan keyed by grn:b")
	outcome := apply(t, applier, platform, "id-x", object(t, "Bot", "team-a", "other", nil))
	assert.Equal(t, declaration.Conflict, outcome.Result)
	assert.Contains(t, outcome.Message, `"org-b"`)
}

func TestContained_ClaimsEachNamespaceItMakesForTheManagersRelease(t *testing.T) {
	kube := clustertest.New()
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

	assert.Equal(t, declaration.Applied, apply(t, applier, a, "id", object(t, "Bot", "org-a", "bot", nil)).Result)

	assert.Equal(t, managerRelease, kube.Claim("org-a"))
	assert.Equal(t, []string{"namespace org-a", "claim org-a", "quota org-a"}, kube.Calls()[:3],
		"the namespace is claimed before anything is written in it")
}

func TestContained_ReportsANamespaceClaimedForAnotherReleaseAsAConflictAndWritesNothing(t *testing.T) {
	kube := clustertest.New()
	kube.SeedClaim("org-a", "grn:a", "other-system/garam")
	applier := defaultcluster.NewContained(kube, limits(t), managerRelease)

	outcome := apply(t, applier, a, "id", object(t, "Bot", "org-a", "bot", nil))

	assert.Equal(t, declaration.Conflict, outcome.Result)
	assert.Equal(t, "other-system/garam", kube.Claim("org-a"), "another release's claim is left as it is")
	assert.Zero(t, kube.Count("org-a", "Bot"))
}
