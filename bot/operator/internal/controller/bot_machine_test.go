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
	corev1 "k8s.io/api/core/v1"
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
	// written is each file written into a Machine, by the Machine and its path.
	written map[string][]byte
	// snapshots is each snapshot taken, ready at once.
	snapshots map[v1alpha1.Name]v1alpha1.Snapshot
}

func (p *machineProvider) Capabilities(context.Context) (v1alpha1.Capabilities, error) {
	return v1alpha1.Capabilities{Egress: p.egress, Snapshot: true}, nil
}

// Create holds a name to its spec as a naru Machine does: a name under another spec is a conflict,
// and a restore's disk is its snapshot's (SNAP-2).
func (p *machineProvider) Create(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	held, had := p.machines[name]
	if had && !v1alpha1.SameSpec(held, spec) {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s holds another spec", v1alpha1.ErrConflict, name)
	}
	if from, ok := p.snapshots[spec.FromSnapshot]; !had && spec.FromSnapshot != "" &&
		(!ok || from.DiskBytes != spec.Resources.DiskBytes) {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrInvalid, spec.FromSnapshot)
	}
	p.machines[name] = spec
	if !had {
		p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
	}
	return v1alpha1.Workspace{Name: name, Spec: spec, Status: p.status[name]}, !had, nil
}

func (p *machineProvider) Start(_ context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	p.status[name] = v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
	return v1alpha1.Workspace{Name: name, Spec: p.machines[name], Status: p.status[name]}, nil
}

func (p *machineProvider) Snapshot(_ context.Context, name, of v1alpha1.Name) (v1alpha1.Snapshot, bool, error) {
	snapshot := v1alpha1.Snapshot{
		Name: name, Workspace: of, DiskBytes: p.machines[of].Resources.DiskBytes, Phase: v1alpha1.SnapshotReady,
	}
	p.snapshots[name] = snapshot
	return snapshot, true, nil
}

func (p *machineProvider) GetSnapshot(_ context.Context, name v1alpha1.Name) (v1alpha1.Snapshot, error) {
	snapshot, ok := p.snapshots[name]
	if !ok {
		return v1alpha1.Snapshot{}, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
	}
	return snapshot, nil
}

func (p *machineProvider) DeleteSnapshot(_ context.Context, name v1alpha1.Name) error {
	delete(p.snapshots, name)
	return nil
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
	delete(p.status, name)
	return nil
}

func (p *machineProvider) WriteFile(_ context.Context, name v1alpha1.Name, path string, content []byte) error {
	p.written[string(name)+path] = content
	return nil
}

func (*machineProvider) ReadFileBounded(context.Context, v1alpha1.Name, string, int64) ([]byte, error) {
	return nil, v1alpha1.ErrUnsupported
}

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
	require.NoError(t, corev1.AddToScheme(scheme))
	kube := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&botv1.Bot{}).Build()
	provider := &machineProvider{
		egress: egress, machines: map[v1alpha1.Name]v1alpha1.Spec{},
		status: map[v1alpha1.Name]v1alpha1.Status{}, full: map[v1alpha1.Name]bool{}, written: map[string][]byte{},
		snapshots: map[v1alpha1.Name]v1alpha1.Snapshot{},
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

// connect gives the cluster's Machines the connector at url, whose trust bundle is trust, published
// where trust is not empty.
func (c *machineCluster) connect(url, trust string) {
	c.t.Helper()
	machines, err := machinehost.New(c.provider, machinehost.Config{
		Image: "registry.example/garam-bot@sha256:" + fmt.Sprintf("%064d", 1), Command: []string{"/garam-bot", "run"},
		Cap: c.r.MachineCap, MemoryBytes: 12 * machineGiB,
		Size:         machinehost.Size{CPU: 1, MemoryBytes: 2 * machineGiB, DiskBytes: 10 * machineGiB},
		ConnectorURL: url,
	})
	require.NoError(c.t, err)
	c.r.Machines = machines
	c.r.MachineConnector = &MachineConnector{Reader: c.client}
	c.r.TrustNamespace, c.r.TrustConfigMap, c.r.TrustKey, c.r.Audience = botReleaseNS, botTrustConfigMap, trustKeyForTest, "garam-connector"
	if trust != "" {
		require.NoError(c.t, c.client.Create(c.t.Context(), &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: botReleaseNS, Name: botTrustConfigMap},
			Data:       map[string]string{trustKeyForTest: trust},
		}))
	}
}

// garamBot makes a Bot garam applied in namespace.
func (c *machineCluster) garamBot(namespace, name string) *botv1.Bot {
	c.t.Helper()
	c.made++
	bot := &botv1.Bot{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: namespace, UID: types.UID(fmt.Sprintf("uid-%02d", c.made)), Generation: 1,
		CreationTimestamp: metav1.NewTime(time.Date(2026, 12, 13, 0, 0, c.made, 0, time.UTC)),
	}}
	require.NoError(c.t, botv1.MarkGaramOwned(bot, botv1.GaramDeclaration{
		Cluster: "grn:acme/iam/cluster/default", ID: "decl-" + name, Generation: 1,
	}))
	require.NoError(c.t, c.client.Create(c.t.Context(), bot))
	return bot
}

func TestReconcileMachine_GivesAGaramBotsMachineATokenBoundToItsMarkerAndTheConnectorsTrust(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.connect("https://connector.example:8443", "trust-bundle")
	c.claim("org-a", "garam-system/garam")
	bot := c.garamBot("org-a", "triage")
	name := string(machinehost.NameOf(bot.UID))

	got, result := c.reconcile(bot)

	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason)
	marker := &corev1.Secret{}
	require.NoError(t, c.client.Get(t.Context(), client.ObjectKey{Namespace: bot.Namespace, Name: "triage-machine"}, marker))
	assert.True(t, metav1.IsControlledBy(marker, got), "the marker is the Bot's")
	assert.Empty(t, marker.Data, "the marker holds nothing")
	account := &corev1.ServiceAccount{}
	require.NoError(t, c.client.Get(t.Context(), client.ObjectKey{Namespace: bot.Namespace, Name: "triage"}, account))
	assert.True(t, metav1.IsControlledBy(account, got))
	assert.Equal(t, []byte("fake-token"), c.provider.written[name+"/run/garam-bot/credentials/credential"])
	assert.Equal(t, []byte("trust-bundle"), c.provider.written[name+"/run/garam-bot/credentials/connector-trust.pem"])
	assert.Equal(t, machinePoll, result.RequeueAfter, "the token is renewed long after the next look")
	for _, condition := range got.Status.Conditions {
		assert.NotContains(t, condition.Message, "fake-token", "the token is in no status")
	}

	c.r.MachineConnector.Now = func() time.Time { return time.Now().Add(machineTokenRenew - 5*time.Second) }
	_, result = c.reconcile(bot)
	assert.Equal(t, 5*time.Second, result.RequeueAfter.Round(time.Second), "a token due for renewal sooner is looked at then")
}

func TestReconcileMachine_GivesNoCredentialToABotNotGaramsOrBeforeTheConnectorsTrust(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.connect("https://connector.example:8443", "")
	c.claim("org-a", "garam-system/garam")
	local := c.bot("org-a", "local", nil)
	waiting := c.garamBot("org-a", "triage")

	c.reconcile(local)
	got, _ := c.reconcile(waiting)

	for path := range c.provider.written {
		assert.NotContains(t, path, "/run/garam-bot/credentials/", "a Machine is given a credential")
	}
	assert.Equal(t, reasonWaitingForTrust, condition(got, botv1.ConditionRunning).Reason)
	assert.Equal(t, reasonStarting, condition(got, botv1.ConditionAvailable).Reason)
	_, made := c.provider.machines[machinehost.NameOf(waiting.UID)]
	assert.False(t, made, "no Machine waits on a credential it cannot get")
}

func TestReconcileMachine_BindsNoTokenToAMarkerAnotherWriterHolds(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.connect("https://connector.example:8443", "trust-bundle")
	c.claim("org-a", "garam-system/garam")
	bot := c.garamBot("org-a", "triage")
	require.NoError(t, c.client.Create(t.Context(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: bot.Namespace, Name: "triage-machine"},
	}))

	_, err := c.r.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(bot)})

	require.ErrorContains(t, err, "is not the Bot's")
	assert.Empty(t, c.provider.written)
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

func TestReconcileMachine_GivesABotWhosePlanSizeChangedAMachineOfTheNewSizeAndKeepsItsDisk(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", map[string]string{annotationMachineCPU: "1", annotationMachineMemory: "2Gi", annotationMachineDisk: "10Gi"})
	got, _ := c.reconcile(bot)

	got.Annotations = map[string]string{annotationMachineCPU: "2", annotationMachineMemory: "4Gi", annotationMachineDisk: "20Gi"}
	require.NoError(t, c.client.Update(t.Context(), got))
	got, _ = c.reconcile(got)
	assert.Equal(t, metav1.ConditionFalse, condition(got, botv1.ConditionRunning).Status,
		"the Machine is stopped while a snapshot keeps its data")
	got, _ = c.reconcile(got)

	assert.Equal(t, v1alpha1.Resources{CPU: 2, MemoryBytes: 4 * machineGiB, DiskBytes: 10 * machineGiB},
		c.provider.machines[machinehost.NameOf(bot.UID)].Resources,
		"the Machine is of the plan's new CPU and memory, and keeps the disk its data is on")
	running := condition(got, botv1.ConditionRunning)
	assert.Equal(t, metav1.ConditionTrue, running.Status)
	assert.Contains(t, running.Message, "does not grow a disk in place")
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

// ask writes a start word for bot's stopped Machine into its spec, as garam's declaration carries it.
func (c *machineCluster) ask(bot *botv1.Bot, at time.Time) *botv1.Bot {
	c.t.Helper()
	got := &botv1.Bot{}
	require.NoError(c.t, c.client.Get(c.t.Context(), client.ObjectKeyFromObject(bot), got))
	got.Spec.WorkspaceStart = &metav1.Time{Time: at}
	require.NoError(c.t, c.client.Update(c.t.Context(), got))
	return got
}

func TestReconcileMachine_StartsAMachineOnAWordInTheBotsSpecGivenAfterTheStop(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "triage", nil)
	c.reconcile(bot)
	stop := time.Now().Add(-time.Hour)
	c.provider.status["bot-uid-01"] = v1alpha1.Status{
		Phase: v1alpha1.PhaseStopped, Reason: v1alpha1.StopEgressLimit, StoppedAt: stop}

	got, _ := c.reconcile(c.ask(bot, stop.Add(-time.Minute)))
	assert.Equal(t, reasonEgressLimit, condition(got, botv1.ConditionRunning).Reason, "a word before the stop")

	got, _ = c.reconcile(c.ask(bot, stop.Add(time.Minute)))
	assert.Equal(t, reasonBotRunning, condition(got, botv1.ConditionRunning).Reason)
	assert.Equal(t, v1alpha1.PhaseRunning, c.provider.status["bot-uid-01"].Phase)
}

func TestReconcileMachine_SaysAStartOnAWordWasRefusedWhileTheDiskIsStillFull(t *testing.T) {
	c := newMachineCluster(t, 6, true)
	c.claim("org-a", "garam-system/garam")
	bot := c.bot("org-a", "full", nil)
	c.reconcile(bot)
	c.provider.full["bot-uid-01"] = true
	got, _ := c.reconcile(bot)
	require.Equal(t, reasonDiskFull, condition(got, botv1.ConditionAvailable).Reason)
	assert.NotContains(t, condition(got, botv1.ConditionAvailable).Message, "refused")

	got, _ = c.reconcile(c.ask(bot, time.Now().Add(time.Minute)))

	available := condition(got, botv1.ConditionAvailable)
	assert.Equal(t, reasonDiskFull, available.Reason)
	assert.Contains(t, available.Message, "The start asked for it was refused: its data volume is still full")
	assert.Equal(t, v1alpha1.PhaseStopped, c.provider.status["bot-uid-01"].Phase)
}
