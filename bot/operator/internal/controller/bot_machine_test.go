package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	coordinationv1 "k8s.io/api/coordination/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinehost"
	"github.com/garamsh/garam/bot/pkg/diskusage"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

const machineGiB = 1 << 30

// machineProvider is the workspace provider in memory: every Machine it holds runs, and so does each
// process.
type machineProvider struct {
	egress   bool
	machines map[v1alpha1.Name]v1alpha1.Spec
	status   map[v1alpha1.Name]v1alpha1.Status
	full     map[v1alpha1.Name]bool
}

func (p *machineProvider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return v1alpha1.Capabilities{Egress: p.egress}, nil
}

// Create holds a name to its spec as a naru Machine does: a name under another spec is a conflict.
func (p *machineProvider) Create(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	if held, had := p.machines[name]; had && !v1alpha1.SameSpec(held, spec) {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s holds another spec", v1alpha1.ErrConflict, name)
	}
	p.machines[name] = spec
	return v1alpha1.Workspace{Name: name, Spec: spec, Status: v1alpha1.Status{Phase: v1alpha1.PhaseRunning}}, true, nil
}

func (p *machineProvider) List(context.Context) ([]v1alpha1.Workspace, error) {
	var out []v1alpha1.Workspace
	for name, spec := range p.machines {
		out = append(out, v1alpha1.Workspace{Name: name, Spec: spec, Status: p.status[name]})
	}
	return out, nil
}

func (p *machineProvider) Stop(_ context.Context, name v1alpha1.Name, _ time.Duration) (v1alpha1.Workspace, error) {
	p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped}
	return v1alpha1.Workspace{Name: name, Spec: p.machines[name], Status: p.status[name]}, nil
}

// Exec answers the runtime's disk verb: the data volume is full where full says so.
func (p *machineProvider) Exec(_ context.Context, name v1alpha1.Name, _ v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	usage := diskusage.Usage{SizeBytes: 10 * machineGiB, AvailableBytes: machineGiB}
	if p.full[name] {
		usage.AvailableBytes = 0
	}
	out, err := json.Marshal(usage)
	return v1alpha1.ExecResult{Stdout: out}, err
}

func (p *machineProvider) Delete(_ context.Context, name v1alpha1.Name) error {
	delete(p.machines, name)
	return nil
}

func (*machineProvider) WriteFile(context.Context, v1alpha1.Name, string, []byte) error { return nil }

func (*machineProvider) StartProcess(
	context.Context, v1alpha1.Name, string, []string, time.Duration,
) (naruworkspace.Process, error) {
	return naruworkspace.Process{Running: true}, nil
}

// machineCluster is a manager's view of a cluster of organizations' namespaces, each claimed for the
// release, and the reconciler that hosts their Bots in Machines.
type machineCluster struct {
	t        *testing.T
	client   client.Client
	provider *machineProvider
	r        *BotReconciler
	made     int
}

func newMachineCluster(t *testing.T, capacity int, egress bool) *machineCluster {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	require.NoError(t, coordinationv1.AddToScheme(scheme))
	kube := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&botv1.Bot{}).Build()
	provider := &machineProvider{
		egress: egress, machines: map[v1alpha1.Name]v1alpha1.Spec{},
		status: map[v1alpha1.Name]v1alpha1.Status{}, full: map[v1alpha1.Name]bool{},
	}
	host, err := machinehost.New(provider, machinehost.Config{
		Image: "registry.example/garam-bot@sha256:" + fmt.Sprintf("%064d", 1), Command: []string{"/garam-bot", "run"},
		Cap: capacity, MemoryBytes: 12 * machineGiB,
		Size: machinehost.Size{CPU: 1, MemoryBytes: 2 * machineGiB, DiskBytes: 10 * machineGiB},
	})
	require.NoError(t, err)
	return &machineCluster{t: t, client: kube, provider: provider, r: &BotReconciler{
		Client: kube, Scheme: scheme, Release: "garam-system/garam", Machines: host, MachineCap: capacity,
		machineWake: make(chan event.GenericEvent, 1),
	}}
}

// claim claims namespace for the release.
func (c *machineCluster) claim(namespace string, holder string) {
	c.t.Helper()
	require.NoError(c.t, c.client.Create(c.t.Context(), &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{Name: ClaimLeaseName, Namespace: namespace},
		Spec:       coordinationv1.LeaseSpec{HolderIdentity: ptr.To(holder)},
	}))
}

// bot makes a Bot in namespace, a second after the last.
func (c *machineCluster) bot(namespace, name string, annotations map[string]string) *botv1.Bot {
	c.t.Helper()
	c.made++
	bot := &botv1.Bot{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: namespace, UID: types.UID(fmt.Sprintf("uid-%02d", c.made)), Generation: 1,
		CreationTimestamp: metav1.NewTime(time.Date(2026, 12, 13, 0, 0, c.made, 0, time.UTC)), Annotations: annotations,
	}}
	require.NoError(c.t, c.client.Create(c.t.Context(), bot))
	return bot
}

// reconcile reconciles bot and reads it again.
func (c *machineCluster) reconcile(bot *botv1.Bot) (*botv1.Bot, ctrl.Result) {
	c.t.Helper()
	result, err := c.r.Reconcile(c.t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(bot)})
	require.NoError(c.t, err)
	got := &botv1.Bot{}
	require.NoError(c.t, c.client.Get(c.t.Context(), client.ObjectKeyFromObject(bot), got))
	return got, result
}

func condition(bot *botv1.Bot, kind string) *metav1.Condition {
	return meta.FindStatusCondition(bot.Status.Conditions, kind)
}

func TestReconcileMachine_RunsABotInAMachineOfItsOwnAndBuildsNoPod(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{annotationMachineCPU: "2", annotationMachineMemory: "4Gi", annotationMachineDisk: "20Gi"})

	got, result := c.reconcile(bot)

	assert.Equal(t, metav1.ConditionTrue, condition(got, botv1.ConditionRunning).Status)
	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason)
	assert.Nil(t, condition(got, botv1.ConditionAvailable), "nothing here knows whether the bot can take a message")
	assert.Equal(t, machinePoll, result.RequeueAfter)
	spec := c.provider.machines[machinehost.NameOf(bot.UID)]
	assert.Equal(t, v1alpha1.Resources{CPU: 2, MemoryBytes: 4 * machineGiB, DiskBytes: 20 * machineGiB}, spec.Resources,
		"the Machine is the size the plan gave")
}

func TestReconcileMachine_QueuesTheBotPastTheClusterCapAndSaysWhereItWaits(t *testing.T) {
	c := newMachineCluster(t, 2, true)
	c.claim("org-a", "garam-system/garam")
	c.claim("org-b", "garam-system/garam")
	first, second := c.bot("org-a", "one", nil), c.bot("org-b", "two", nil)
	third, fourth := c.bot("org-a", "three", nil), c.bot("org-b", "four", nil)

	for _, bot := range []*botv1.Bot{fourth, third, second, first} {
		c.reconcile(bot)
	}
	got3, _ := c.reconcile(third)
	got4, _ := c.reconcile(fourth)

	assert.Len(t, c.provider.machines, 2, "two organizations share the cluster's cap of 2")
	running := condition(got3, botv1.ConditionRunning)
	assert.Equal(t, metav1.ConditionFalse, running.Status)
	assert.Equal(t, reasonQueued, running.Reason)
	assert.Contains(t, running.Message, "position 1 of 2")
	assert.Contains(t, condition(got4, botv1.ConditionRunning).Message, "position 2 of 2")
	available := condition(got3, botv1.ConditionAvailable)
	assert.Equal(t, reasonQueued, available.Reason, "STA-2's Queued (release 0.12.0), so the platform reads it")
	assert.Equal(t, running.Message, available.Message)
}

func TestReconcileMachine_ReportsABotTheProviderCannotHostAsRefusedWithItsReasonAndRunsNoMachine(t *testing.T) {
	c := newMachineCluster(t, 6, false)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", nil)

	got, _ := c.reconcile(bot)

	running := condition(got, botv1.ConditionRunning)
	assert.Equal(t, reasonRefused, running.Reason)
	assert.Contains(t, running.Message, "egress")
	assert.Equal(t, reasonFailed, condition(got, botv1.ConditionAvailable).Reason)
	assert.Contains(t, condition(got, botv1.ConditionAvailable).Message, "Refused: ")
	assert.Empty(t, c.provider.machines)
}

func TestReconcileMachine_RefusesABotWhoseSizeAnnotationIsUnreadable(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{annotationMachineMemory: "lots"})

	got, _ := c.reconcile(bot)

	assert.Equal(t, reasonRefused, condition(got, botv1.ConditionRunning).Reason)
	assert.Contains(t, condition(got, botv1.ConditionRunning).Message, annotationMachineMemory)
	assert.Empty(t, c.provider.machines)
}

func TestReconcileMachine_HostsNothingForANamespaceClaimedForAnotherRelease(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "elsewhere/release")
	bot := c.bot("org-a", "triage", nil)

	got, _ := c.reconcile(bot)

	assert.Nil(t, condition(got, botv1.ConditionRunning))
	assert.Empty(t, c.provider.machines)
}

// A namespace the default cluster's connector makes and claims after the manager started has its Bots
// hosted once the claim is written: the claim wakes them, with no restart (ADR-0313).
func TestReconcileMachine_HostsTheBotsOfANamespaceOnceItIsClaimed(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	bot := c.bot("org-new", "triage", nil)
	got, _ := c.reconcile(bot)
	require.Nil(t, condition(got, botv1.ConditionRunning), "control: an unclaimed namespace hosts nothing")

	c.claim("org-new", "garam-system/garam")
	lease := &coordinationv1.Lease{}
	require.NoError(t, c.client.Get(t.Context(), client.ObjectKey{Namespace: "org-new", Name: ClaimLeaseName}, lease))
	woken := c.r.botsOfClaim(t.Context(), lease)
	require.Equal(t, []reconcile.Request{{NamespacedName: client.ObjectKeyFromObject(bot)}}, woken)
	got, _ = c.reconcile(bot)

	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason)
	assert.Contains(t, c.provider.machines, machinehost.NameOf(bot.UID))
}

func TestReconcileMachine_DeletesTheMachineOfABotThatIsGone(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	kept, gone := c.bot("org-a", "kept", nil), c.bot("org-a", "gone", nil)
	c.reconcile(kept)
	c.reconcile(gone)
	require.Len(t, c.provider.machines, 2)

	require.NoError(t, c.client.Delete(t.Context(), gone))
	c.reconcile(kept)

	assert.Contains(t, c.provider.machines, machinehost.NameOf(kept.UID))
	assert.NotContains(t, c.provider.machines, machinehost.NameOf(gone.UID))
}

func TestReconcileMachine_WakesTheQueuedBotsWhenAMachineIsFreed(t *testing.T) {
	c := newMachineCluster(t, 2, true)
	c.claim("org-a", "garam-system/garam")
	kept, running, queued := c.bot("org-a", "kept", nil), c.bot("org-a", "running", nil), c.bot("org-a", "queued", nil)
	c.reconcile(kept)
	c.reconcile(running)
	got, _ := c.reconcile(queued)
	require.Equal(t, reasonQueued, condition(got, botv1.ConditionRunning).Reason)
	require.Empty(t, c.r.machineWake, "nothing was freed yet")

	require.NoError(t, c.client.Delete(t.Context(), running))
	_, err := c.r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(running)})
	require.NoError(t, err)

	require.Len(t, c.r.machineWake, 1, "the sweep that freed the Machine wakes the queue")
	assert.Equal(t, []reconcile.Request{{NamespacedName: client.ObjectKeyFromObject(queued)}},
		c.r.queuedBots(t.Context(), (<-c.r.machineWake).Object), "a wake reaches the queued Bots alone")
	got, _ = c.reconcile(queued)
	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason, "it takes the freed place")
}

func TestReconcileMachine_StopsABotThatFillsItsDiskSaysSoAndWakesTheQueue(t *testing.T) {
	c := newMachineCluster(t, 1, true)
	c.claim("org-a", "garam-system/garam")
	full, queued := c.bot("org-a", "full", nil), c.bot("org-a", "queued", nil)
	c.reconcile(full)
	got, _ := c.reconcile(queued)
	require.Equal(t, reasonQueued, condition(got, botv1.ConditionRunning).Reason)

	c.provider.full["bot-uid-01"] = true
	got, _ = c.reconcile(full)

	assert.Equal(t, reasonDiskFull, condition(got, botv1.ConditionRunning).Reason)
	assert.Equal(t, metav1.ConditionFalse, condition(got, botv1.ConditionAvailable).Status)
	assert.Equal(t, reasonDiskFull, condition(got, botv1.ConditionAvailable).Reason)
	assert.Equal(t, v1alpha1.PhaseStopped, c.provider.status["bot-uid-01"].Phase)
	require.Len(t, c.r.machineWake, 1, "the stop freed a place, which wakes the queue")
	<-c.r.machineWake
	got, _ = c.reconcile(queued)
	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason, "it takes the freed place")

	got, _ = c.reconcile(full)
	assert.Equal(t, reasonDiskFull, condition(got, botv1.ConditionAvailable).Reason, "the bot stays stopped")
	assert.Empty(t, c.r.machineWake, "a stop already made frees nothing again")
}

func TestReconcileMachine_SaysWhyTheClusterStoppedABotsMachine(t *testing.T) {
	for stop, reason := range map[string]string{v1alpha1.StopEgressLimit: reasonEgressLimit, "maintenance": reasonStopped} {
		t.Run(stop, func(t *testing.T) {
			c := newMachineCluster(t, 6, true)
			c.claim("org-a", "garam-system/garam")
			bot := c.bot("org-a", "triage", nil)
			c.reconcile(bot)
			c.provider.status["bot-uid-01"] = v1alpha1.Status{Phase: v1alpha1.PhaseStopped, Reason: stop}

			got, _ := c.reconcile(bot)

			assert.Equal(t, metav1.ConditionFalse, condition(got, botv1.ConditionRunning).Status)
			assert.Equal(t, reason, condition(got, botv1.ConditionAvailable).Reason)
		})
	}
}

func TestReconcileMachine_GivesABotWhosePlanSizeChangedAMachineOfTheNewSize(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{annotationMachineCPU: "1", annotationMachineMemory: "2Gi", annotationMachineDisk: "10Gi"})
	got, _ := c.reconcile(bot)

	got.Annotations = map[string]string{annotationMachineCPU: "2", annotationMachineMemory: "4Gi", annotationMachineDisk: "20Gi"}
	require.NoError(t, c.client.Update(t.Context(), got))
	got, _ = c.reconcile(got)

	assert.Equal(t, v1alpha1.Resources{CPU: 2, MemoryBytes: 4 * machineGiB, DiskBytes: 20 * machineGiB},
		c.provider.machines[machinehost.NameOf(bot.UID)].Resources, "the Machine is of the plan's new size")
	assert.Equal(t, metav1.ConditionTrue, condition(got, botv1.ConditionRunning).Status)
}

func TestReconcileMachine_SaysABotRunsInItsEarlierSizeWhileTheNewOneWaitsForMemory(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{annotationMachineMemory: "4Gi"})
	other := c.bot("org-a", "other", map[string]string{annotationMachineMemory: "6Gi"})
	got, _ := c.reconcile(bot)
	c.reconcile(other)

	got.Annotations = map[string]string{annotationMachineMemory: "8Gi"} // 6 GiB held by the other leaves 6
	require.NoError(t, c.client.Update(t.Context(), got))
	got, _ = c.reconcile(got)

	running := condition(got, botv1.ConditionRunning)
	assert.Equal(t, metav1.ConditionTrue, running.Status)
	assert.Contains(t, running.Message, "earlier size")
	assert.Equal(t, uint64(4*machineGiB), c.provider.machines[machinehost.NameOf(bot.UID)].Resources.MemoryBytes)
}

func TestReconcileMachine_BindsTheMachineOfABotWithAModelKeyToItsSecret(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{
		annotationLLMBinding: "mk-0123",
		annotationLLMHost:    "api.anthropic.com:443",
		annotationLLMEnv:     `{"ANTHROPIC_BASE_URL":"http://$(MACHINE_GATEWAY):8090/llm/mk-0123/","ANTHROPIC_API_KEY":"$(MACHINE_LLM_TOKEN)"}`,
	})

	got, _ := c.reconcile(bot)

	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason)
	spec := c.provider.machines[machinehost.NameOf(bot.UID)]
	require.Len(t, spec.SecretBindings, 1)
	assert.Equal(t, "mk-0123", spec.SecretBindings[0].Secret)
	assert.Equal(t, []string{"api.anthropic.com:443"}, spec.GatewayHosts)
	assert.Equal(t, spec.SecretBindings[0].Placeholder, spec.Env["ANTHROPIC_API_KEY"], "the engine's key is the Machine's token")
	assert.Equal(t, "http://$(MACHINE_GATEWAY):8090/llm/mk-0123/", spec.Env["ANTHROPIC_BASE_URL"])
}

func TestReconcileMachine_RefusesABotWithPartOfTheModelKeyAnnotations(t *testing.T) {
	for name, annotations := range map[string]map[string]string{
		"no host": {annotationLLMBinding: "mk-0123", annotationLLMEnv: `{"ANTHROPIC_API_KEY":"$(MACHINE_LLM_TOKEN)"}`},
		"an env that is no object": {
			annotationLLMBinding: "mk-0123", annotationLLMHost: "api.anthropic.com:443", annotationLLMEnv: `["x"]`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newMachineCluster(t, 6, true)
			c.claim("org-a", "garam-system/garam")
			bot := c.bot("org-a", "triage", annotations)

			got, _ := c.reconcile(bot)

			assert.Equal(t, reasonRefused, condition(got, botv1.ConditionRunning).Reason)
			assert.Contains(t, condition(got, botv1.ConditionRunning).Message, "llm.garam.sh/")
			assert.Empty(t, c.provider.machines)
		})
	}
}
