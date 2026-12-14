package controller

import (
	"context"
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

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinehost"
	"github.com/garamsh/garam/bot/pkg/naruworkspace"
)

const machineGiB = 1 << 30

// machineProvider is the workspace provider in memory: every Machine it holds runs, and so does each
// process.
type machineProvider struct {
	egress   bool
	machines map[v1alpha1.Name]v1alpha1.Spec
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
		out = append(out, v1alpha1.Workspace{Name: name, Spec: spec})
	}
	return out, nil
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
	provider := &machineProvider{egress: egress, machines: map[v1alpha1.Name]v1alpha1.Spec{}}
	host, err := machinehost.New(provider, machinehost.Config{
		Image: "registry.example/garam-bot@sha256:" + fmt.Sprintf("%064d", 1), Command: []string{"/garam-bot", "run"},
		Cap: capacity, MemoryBytes: 12 * machineGiB,
		Size: machinehost.Size{CPU: 1, MemoryBytes: 2 * machineGiB, DiskBytes: 10 * machineGiB},
	})
	require.NoError(t, err)
	return &machineCluster{t: t, client: kube, provider: provider, r: &BotReconciler{
		Client: kube, Scheme: scheme, Release: "garam-system/garam", Machines: host, MachineCap: capacity,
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
	assert.Equal(t, reasonWaitingForWorkspace, available.Reason, "a reason STA-2 names, so the platform reads it")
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
