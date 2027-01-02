package podworkspace

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	fakediscovery "k8s.io/client-go/discovery/fake"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const (
	testNamespace = "workspaces"
	testHelper    = "registry.example/helper@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	testImage     = "registry.example/image@sha256:1111111111111111111111111111111111111111111111111111111111111111"
)

// recordingGuest answers what the Pod would and records what it was asked.
type recordingGuest struct {
	result   v1alpha1.ExecResult
	commands [][]string
	stdin    [][]byte
	deadline bool
	dialed   []uint16
}

func (g *recordingGuest) Exec(ctx context.Context, _ string, command []string, stdin []byte) (v1alpha1.ExecResult, error) {
	_, g.deadline = ctx.Deadline()
	g.commands = append(g.commands, command)
	g.stdin = append(g.stdin, stdin)

	return g.result, nil
}

func (g *recordingGuest) Dial(_ context.Context, _ string, port uint16) (net.Conn, error) {
	g.dialed = append(g.dialed, port)
	client, server := net.Pipe()
	_ = server.Close()

	return client, nil
}

type fixture struct {
	provider *Provider
	kube     *fake.Clientset
	guest    *recordingGuest
}

func newFixture(t *testing.T, egress, snapshots bool) *fixture {
	t.Helper()
	kube := fake.NewClientset()
	discovery, ok := kube.Discovery().(*fakediscovery.FakeDiscovery)
	require.True(t, ok)
	if snapshots {
		discovery.Resources = []*metav1.APIResourceList{{GroupVersion: snapshotGroupVersion, APIResources: []metav1.APIResource{{Name: "volumesnapshots"}}}}
	}
	guest := &recordingGuest{}

	return &fixture{
		provider: &Provider{
			cfg:       Config{Namespace: testNamespace, HelperImage: testHelper, Egress: egress, AdmitTimeout: 20 * time.Millisecond},
			kube:      kube,
			dynamic:   dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()),
			discovery: discovery,
			guest:     guest,
			pollEvery: time.Millisecond,
		},
		kube:  kube,
		guest: guest,
	}
}

func testSpec() v1alpha1.Spec {
	return v1alpha1.Spec{
		Image:     testImage,
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 64 << 20, DiskBytes: 1 << 30},
		Env:       map[string]string{"TOKEN": "hunter2"},
		Ports:     []uint16{7},
	}
}

// run marks the workspace's Pod as the kubelet would once its container runs.
func (f *fixture) run(t *testing.T, name v1alpha1.Name) {
	t.Helper()
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(t.Context(), string(name), metav1.GetOptions{})
	require.NoError(t, err)
	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: containerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
	_, err = f.kube.CoreV1().Pods(testNamespace).UpdateStatus(t.Context(), pod, metav1.UpdateOptions{})
	require.NoError(t, err)
}

func TestCreateMakesClaimPolicyAndPodAndIsIdempotent(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()

	ws, created, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, map[string]string{"TOKEN": v1alpha1.Redacted}, ws.Spec.Env, "a read never returns an env value")

	_, err = f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	_, err = f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	_, err = f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)

	_, created, err = f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	assert.False(t, created, "the same spec is the same workspace")

	other := testSpec()
	other.Resources.DiskBytes = 2 << 30
	_, _, err = f.provider.Create(ctx, "one", other)
	assert.ErrorIs(t, err, v1alpha1.ErrConflict, "another data volume")
}

// An upgrade's image is a new workload on the same claim: the Pod is made again of the new spec, and
// the claim, which binds the data volume, is the one the workspace had (LIFE-7, garamsh/garam#2267).
func TestCreateUnderAnotherImageReplacesThePodAndKeepsTheClaim(t *testing.T) {
	f := newFixture(t, true, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")
	before, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)

	upgraded := testSpec()
	upgraded.Image = "registry.example/image@sha256:" + strings.Repeat("c", 64)
	upgraded.Resources.CPU = 2
	upgraded.Labels = map[string]string{"bot": "g10-bot"}
	upgraded.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: v1alpha1.ProtocolTCP}}
	ws, created, err := f.provider.Create(ctx, "one", upgraded)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, upgraded.Image, ws.Spec.Image, "the read answers the new spec")
	assert.NotEqual(t, v1alpha1.PhaseRunning, ws.Status.Phase, "the new Pod has not started yet")

	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, before.UID, claim.UID, "the claim, and the data volume it binds, is kept")
	assert.Equal(t, "g10-bot", claim.Labels["bot"])
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, upgraded.Image, pod.Spec.Containers[0].Image, "the Pod runs the new image")
	assert.Equal(t, "g10-bot", pod.Labels["bot"])
	policy, err := f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Len(t, policy.Spec.Egress, 1, "the policy holds the new egress")

	_, created, err = f.provider.Create(ctx, "one", upgraded)
	require.NoError(t, err)
	assert.False(t, created, "the new spec is now the workspace's")
}

// A stopped workspace keeps no Pod while its spec changes: its next start makes one of the new spec.
func TestCreateUnderAnotherImageOfAStoppedWorkspaceMakesNoPodUntilItStarts(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	_, err = f.provider.Stop(ctx, "one", 0)
	require.NoError(t, err)

	upgraded := testSpec()
	upgraded.Image = "registry.example/image@sha256:" + strings.Repeat("c", 64)
	ws, _, err := f.provider.Create(ctx, "one", upgraded)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseStopped, ws.Status.Phase)
	_, err = f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.True(t, isNotFound(err), "no Pod while stopped: %v", err)

	_, err = f.provider.Start(ctx, "one")
	require.NoError(t, err)
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, upgraded.Image, pod.Spec.Containers[0].Image)
}

func TestCreateRefusesWhatTheClusterCannotDo(t *testing.T) {
	f := newFixture(t, false, false)

	withEgress := testSpec()
	withEgress.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: v1alpha1.ProtocolTCP}}
	_, _, err := f.provider.Create(t.Context(), "one", withEgress)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported, "egress rules without an enforcing network plugin")

	restore := testSpec()
	restore.FromSnapshot = "snap"
	_, _, err = f.provider.Create(t.Context(), "two", restore)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported, "a restore on a cluster that serves no snapshots")

	bound := testSpec()
	bound.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: "stand-in", Secret: "s"}}
	_, _, err = f.provider.Create(t.Context(), "three", bound)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported, "secret bindings, which no egress gateway of a Pod serves")

	shares := testSpec()
	shares.HomeOf = "one"
	_, _, err = f.provider.Create(t.Context(), "four", shares)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported, "another's data volume")
}

func TestCapabilitiesFollowTheClusterAndTheConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name              string
		egress, snapshots bool
	}{{"neither", false, false}, {"egress", true, false}, {"snapshots", false, true}, {"both", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			caps, err := newFixture(t, tc.egress, tc.snapshots).provider.Capabilities(t.Context())
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.Capabilities{Egress: tc.egress, Snapshot: tc.snapshots, Stdin: true, Labels: true, BoundedRead: true}, caps)
		})
	}
}

// storageClass adds a storage class to the fixture's cluster, the default one where def is set.
func (f *fixture) storageClass(t *testing.T, name string, def, expands bool) {
	t.Helper()
	class := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: name}, Provisioner: "example.com/csi", AllowVolumeExpansion: ptr.To(expands)}
	if def {
		class.Annotations = map[string]string{"storageclass.kubernetes.io/is-default-class": "true"}
	}
	_, err := f.kube.StorageV1().StorageClasses().Create(t.Context(), class, metav1.CreateOptions{})
	require.NoError(t, err)
}

// GrowDisk follows the default storage class, which a claim the provider makes gets, and a place that
// gave the provider no right to read classes grows none (LIFE-8, bot ADR 0094).
func TestCapabilitiesGrowDiskFollowsTheDefaultStorageClass(t *testing.T) {
	for _, tc := range []struct {
		name    string
		classes func(*testing.T, *fixture)
		want    bool
	}{
		{"no class", func(*testing.T, *fixture) {}, false},
		{"default expands", func(t *testing.T, f *fixture) { f.storageClass(t, "fast", true, true) }, true},
		{"default does not expand", func(t *testing.T, f *fixture) { f.storageClass(t, "fixed", true, false) }, false},
		{"only another class expands", func(t *testing.T, f *fixture) {
			f.storageClass(t, "fixed", true, false)
			f.storageClass(t, "fast", false, true)
		}, false},
		{"reading classes is forbidden", func(t *testing.T, f *fixture) {
			f.storageClass(t, "fast", true, true)
			f.kube.PrependReactor("list", "storageclasses", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewForbidden(storagev1.Resource("storageclasses"), "", errors.New("no ClusterRole"))
			})
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, false, false)
			tc.classes(t, f)
			caps, err := f.provider.Capabilities(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want, caps.GrowDisk)
		})
	}
}

// A place that keeps its disks reads no storage class, which it has no right to, and grows none.
func TestAPlaceThatKeepsItsDisksReadsNoStorageClass(t *testing.T) {
	f := newFixture(t, false, false)
	f.storageClass(t, "fast", true, true)
	f.provider.cfg.KeepDisks = true
	_, _, err := f.provider.Create(t.Context(), "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")
	caps, err := f.provider.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.GrowDisk)

	larger := testSpec()
	larger.Resources.DiskBytes = 2 << 30
	_, _, err = f.provider.Create(t.Context(), "one", larger)
	require.ErrorIs(t, err, v1alpha1.ErrConflict)
	assert.ErrorContains(t, err, "this place grows no data volume")
	for _, action := range f.kube.Actions() {
		assert.False(t, action.GetResource().Resource == "storageclasses" && action.GetVerb() != "create", "%s", action.GetVerb())
	}
}

// A class read stands a short while, so a Create, which reads the capabilities, does not read the
// cluster's classes each time.
func TestCapabilitiesReadTheStorageClassesAtMostOnceAWhile(t *testing.T) {
	f := newFixture(t, false, false)
	now := time.Now()
	f.provider.classes.now = func() time.Time { return now }
	f.storageClass(t, "fast", true, false)
	caps, err := f.provider.Capabilities(t.Context())
	require.NoError(t, err)
	require.False(t, caps.GrowDisk)

	class, err := f.kube.StorageV1().StorageClasses().Get(t.Context(), "fast", metav1.GetOptions{})
	require.NoError(t, err)
	class.AllowVolumeExpansion = ptr.To(true)
	_, err = f.kube.StorageV1().StorageClasses().Update(t.Context(), class, metav1.UpdateOptions{})
	require.NoError(t, err)
	caps, err = f.provider.Capabilities(t.Context())
	require.NoError(t, err)
	assert.False(t, caps.GrowDisk, "the class as read a moment ago")

	now = now.Add(classCacheFor)
	caps, err = f.provider.Capabilities(t.Context())
	require.NoError(t, err)
	assert.True(t, caps.GrowDisk, "the class read again once its read is old")
}

// A larger disk grows the claim in place where its class allows expansion: the claim, which binds the
// data volume, is the one the workspace had, its storage request is the larger disk, and the Pod is made
// again on it; a smaller disk after it is refused and leaves the claim as it is (LIFE-8, garamsh/garam#2935).
func TestCreateUnderALargerDiskGrowsTheClaimWhereItsClassAllows(t *testing.T) {
	f := newFixture(t, false, false)
	f.storageClass(t, "fast", true, true)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")
	before, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)

	larger := testSpec()
	larger.Resources.DiskBytes = 2 << 30
	larger.Image = "registry.example/image@sha256:" + strings.Repeat("c", 64)
	ws, created, err := f.provider.Create(ctx, "one", larger)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, larger.Resources, ws.Spec.Resources, "the read answers the larger disk")

	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, before.UID, claim.UID, "the claim, and the data volume it binds, is kept")
	storage := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	assert.Equal(t, "2Gi", storage.String(), "the claim asks the larger disk")
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, larger.Image, pod.Spec.Containers[0].Image, "the Pod is made again under the new spec")
	assert.Equal(t, "one", pod.Spec.Volumes[0].PersistentVolumeClaim.ClaimName, "on the same claim")

	_, created, err = f.provider.Create(ctx, "one", larger)
	require.NoError(t, err)
	assert.False(t, created, "the larger disk is now the workspace's")

	_, _, err = f.provider.Create(ctx, "one", testSpec())
	require.ErrorIs(t, err, v1alpha1.ErrConflict, "a smaller disk")
	assert.Contains(t, err.Error(), "never shrinks")
	claim, err = f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	storage = claim.Spec.Resources.Requests[corev1.ResourceStorage]
	assert.Equal(t, "2Gi", storage.String(), "a refused shrink leaves the claim")
}

// A claim whose class allows no expansion keeps refusing a larger disk, naming its class, and is left as
// it is (LIFE-8).
func TestCreateUnderALargerDiskIsRefusedWhereTheClassDoesNotAllow(t *testing.T) {
	f := newFixture(t, false, false)
	f.storageClass(t, "fixed", true, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)

	larger := testSpec()
	larger.Resources.DiskBytes = 2 << 30
	_, _, err = f.provider.Create(ctx, "one", larger)
	require.ErrorIs(t, err, v1alpha1.ErrConflict)
	assert.Contains(t, err.Error(), `storage class "fixed" does not allow volume expansion`)
	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	storage := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	assert.Equal(t, "1Gi", storage.String())
	held, err := specOf(claim)
	require.NoError(t, err)
	assert.Equal(t, testSpec().Resources, held.Resources, "the claim records the spec it had")
}

func TestStopEndsThePodAndKeepsTheClaim(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")

	ws, err := f.provider.Stop(ctx, "one", 0)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseStopped, ws.Status.Phase)
	_, err = f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err, "the data volume outlives the Pod (DATA-1)")

	ws, err = f.provider.Start(ctx, "one")
	require.NoError(t, err)
	_, err = f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err, "start makes the Pod again")
	assert.NotEqual(t, v1alpha1.PhaseStopped, ws.Status.Phase)
}

func TestDeleteRemovesEverythingAndIsIdempotent(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)

	require.NoError(t, f.provider.Delete(ctx, "one"))
	require.NoError(t, f.provider.Delete(ctx, "one"))
	_, err = f.provider.Get(ctx, "one")
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
	_, err = f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	assert.Error(t, err, "the policy goes with the workspace")
}

func TestListAnswersOnlyWorkspacesOrderedByName(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	for _, name := range []v1alpha1.Name{"b", "a"} {
		_, _, err := f.provider.Create(ctx, name, testSpec())
		require.NoError(t, err)
	}
	stray := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Name: "stray", Namespace: testNamespace, Labels: map[string]string{labelWorkspace: "another"}}}
	_, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Create(ctx, stray, metav1.CreateOptions{})
	require.NoError(t, err)

	list, err := f.provider.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, []v1alpha1.Name{"a", "b"}, []v1alpha1.Name{list[0].Name, list[1].Name})
}

func TestGuestCallsNeedARunningWorkspace(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)

	_, err = f.provider.Exec(ctx, "one", v1alpha1.ExecRequest{Command: []string{"true"}})
	assert.ErrorIs(t, err, v1alpha1.ErrNotRunning, "a Pod that is not running yet")
	_, err = f.provider.ReadFile(ctx, "one", "/workspace/a")
	assert.ErrorIs(t, err, v1alpha1.ErrNotRunning)
	assert.ErrorIs(t, f.provider.WriteFile(ctx, "one", "/workspace/a", nil), v1alpha1.ErrNotRunning)
	_, err = f.provider.Dial(ctx, "one", 7)
	assert.ErrorIs(t, err, v1alpha1.ErrNotRunning)
	assert.Empty(t, f.guest.commands, "nothing reached the Pod")
}

func TestFileCallsGoThroughTheHelperAndNeverAShell(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")

	require.NoError(t, f.provider.WriteFile(ctx, "one", "/workspace/a", []byte("body")))
	f.guest.result = v1alpha1.ExecResult{Stdout: []byte("body")}
	got, err := f.provider.ReadFile(ctx, "one", "/workspace/a")
	require.NoError(t, err)
	assert.Equal(t, []byte("body"), got)

	assert.Equal(t, [][]string{{podguest.HelperPath, "write", "/workspace/a"}, {podguest.HelperPath, "read", "/workspace/a"}}, f.guest.commands)
	assert.Equal(t, []byte("body"), f.guest.stdin[0], "the content goes on stdin, not into a command line")

	f.guest.result = v1alpha1.ExecResult{ExitCode: podguest.ExitFileNotFound}
	_, err = f.provider.ReadFile(ctx, "one", "/workspace/missing")
	assert.ErrorIs(t, err, v1alpha1.ErrFileNotFound)

	f.guest.result = v1alpha1.ExecResult{ExitCode: 1, Stderr: []byte("disk full")}
	err = f.provider.WriteFile(ctx, "one", "/workspace/a", nil)
	require.Error(t, err)
	assert.False(t, errors.Is(err, v1alpha1.ErrFileNotFound))
	assert.Contains(t, err.Error(), "disk full")

	f.guest.result = v1alpha1.ExecResult{ExitCode: podguest.ExitLink, Stderr: []byte("the path passes through a symbolic link")}
	assert.ErrorIs(t, f.provider.WriteFile(ctx, "one", "/run/garam-bot/agent/token", nil), v1alpha1.ErrInvalid,
		"a write through a link is the caller's path refused (FILE-3)")

	f.guest.result = v1alpha1.ExecResult{ExitCode: podguest.ExitUnsupported, Stderr: []byte("unsupported: openat2 is not offered here")}
	err = f.provider.WriteFile(ctx, "one", "/run/garam-bot/agent/token", nil)
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported, "a node that cannot write without following a link says so")
	assert.Contains(t, err.Error(), "openat2")

	_, err = f.provider.ReadFile(ctx, "one", "/proc/self/environ")
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "a system directory is refused before the Pod is reached")
}

func TestBoundedReadGoesThroughTheHelperWithItsLimitAndMapsItsExits(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")

	f.guest.result = v1alpha1.ExecResult{Stdout: []byte("body")}
	got, err := f.provider.ReadFileBounded(ctx, "one", "/workspace/MEMORY.md", 1048576)
	require.NoError(t, err)
	assert.Equal(t, []byte("body"), got)
	assert.Equal(t, [][]string{{podguest.HelperPath, "read", "/workspace/MEMORY.md", "1048576"}}, f.guest.commands)

	for exit, want := range map[int32]error{podguest.ExitFileNotFound: v1alpha1.ErrFileNotFound, podguest.ExitLink: v1alpha1.ErrInvalid, podguest.ExitTooLarge: v1alpha1.ErrFileTooLarge, podguest.ExitUnsupported: v1alpha1.ErrUnsupported} {
		f.guest.result = v1alpha1.ExecResult{ExitCode: exit}
		_, err = f.provider.ReadFileBounded(ctx, "one", "/workspace/MEMORY.md", 10)
		assert.ErrorIs(t, err, want, "helper exit %d", exit)
	}

	n := len(f.guest.commands)
	_, err = f.provider.ReadFileBounded(ctx, "one", "/workspace/MEMORY.md", 0)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "a limit of zero")
	_, err = f.provider.ReadFileBounded(ctx, "one", "/proc/self/environ", 10)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "a system directory")
	assert.Len(t, f.guest.commands, n, "neither reached the Pod")
}

func TestExecBoundsTheCommandByItsTimeout(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")

	_, err = f.provider.Exec(ctx, "one", v1alpha1.ExecRequest{Command: []string{"true"}})
	require.NoError(t, err)
	assert.False(t, f.guest.deadline)
	_, err = f.provider.Exec(ctx, "one", v1alpha1.ExecRequest{Command: []string{"true"}, Timeout: time.Minute})
	require.NoError(t, err)
	assert.True(t, f.guest.deadline)
	_, err = f.provider.Exec(ctx, "one", v1alpha1.ExecRequest{})
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid)
}

func TestDialReachesOnlyTheSpecsPorts(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, "one", testSpec())
	require.NoError(t, err)
	f.run(t, "one")

	conn, err := f.provider.Dial(ctx, "one", 7)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	_, err = f.provider.Dial(ctx, "one", 8)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid)
	assert.Equal(t, []uint16{7}, f.guest.dialed)
}

func TestPodHoldsTheWorkspaceToItsSpec(t *testing.T) {
	spec := testSpec()
	pod := podFor("one", spec, testNamespace, testHelper)

	require.Len(t, pod.Spec.Containers, 1)
	main := pod.Spec.Containers[0]
	assert.Equal(t, spec.Image, main.Image)
	assert.Equal(t, main.Resources.Requests, main.Resources.Limits, "a workspace gets exactly what it asked for")
	assert.False(t, *pod.Spec.AutomountServiceAccountToken, "a workspace holds no cluster credential")
	assert.False(t, *main.SecurityContext.AllowPrivilegeEscalation)
	assert.Equal(t, []corev1.Capability{"ALL"}, main.SecurityContext.Capabilities.Drop)
	assert.True(t, *pod.Spec.SecurityContext.RunAsNonRoot, "PodSecurity restricted asks for it on the pod")
	assert.Equal(t, corev1.SeccompProfileTypeRuntimeDefault, pod.Spec.SecurityContext.SeccompProfile.Type)
	for _, c := range append(pod.Spec.InitContainers, main) {
		assert.True(t, *c.SecurityContext.RunAsNonRoot, "container %s", c.Name)
		assert.False(t, *c.SecurityContext.AllowPrivilegeEscalation, "container %s", c.Name)
		assert.Equal(t, []corev1.Capability{"ALL"}, c.SecurityContext.Capabilities.Drop, "container %s", c.Name)
	}

	var helperMount, dataMount *corev1.VolumeMount
	for i := range main.VolumeMounts {
		switch main.VolumeMounts[i].MountPath {
		case podguest.HelperDir:
			helperMount = &main.VolumeMounts[i]
		case v1alpha1.DataPath:
			dataMount = &main.VolumeMounts[i]
		}
	}
	require.NotNil(t, helperMount)
	assert.True(t, helperMount.ReadOnly, "the workspace cannot rewrite the helper that reads its files")
	require.NotNil(t, dataMount)
	assert.False(t, dataMount.ReadOnly)

	require.Len(t, pod.Spec.InitContainers, 1)
	assert.Equal(t, testHelper, pod.Spec.InitContainers[0].Image)
}

func TestPolicyAdmitsNothingInAndOnlyTheRulesOut(t *testing.T) {
	none := policyFor("one", testSpec(), testNamespace)
	assert.Len(t, none.Spec.PolicyTypes, 2, "both directions are selected, so both are closed")
	assert.Empty(t, none.Spec.Ingress)
	assert.Empty(t, none.Spec.Egress)

	spec := testSpec()
	spec.Egress = []v1alpha1.EgressRule{
		{Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: v1alpha1.ProtocolTCP, Ports: []v1alpha1.PortRange{{First: 80, Last: 90}}},
		{Prefix: netip.MustParsePrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolUDP},
	}
	rules := policyFor("one", spec, testNamespace).Spec.Egress
	require.Len(t, rules, 2)
	assert.Equal(t, "10.0.0.0/8", rules[0].To[0].IPBlock.CIDR)
	assert.Equal(t, int32(90), *rules[0].Ports[0].EndPort)
	assert.Equal(t, corev1.ProtocolUDP, *rules[1].Ports[0].Protocol, "a rule with no ports still names its protocol")
	assert.Nil(t, rules[1].Ports[0].Port)
}

func TestEveryObjectCarriesTheCallersLabels(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	spec := testSpec()
	spec.Labels = map[string]string{"bot.garam.sh/bot-uid": "6d3c0f1e-1b2a-4c5d-8e9f-0a1b2c3d4e5f"}
	want := map[string]string{"bot.garam.sh/bot-uid": "6d3c0f1e-1b2a-4c5d-8e9f-0a1b2c3d4e5f", labelWorkspace: "one"}

	_, _, err := f.provider.Create(ctx, "one", spec)
	require.NoError(t, err)
	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, want, claim.Labels)
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, want, pod.Labels)
	policy, err := f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, want, policy.Labels)
	assert.Equal(t, map[string]string{labelWorkspace: "one"}, policy.Spec.PodSelector.MatchLabels, "the policy selects its workspace, not every pod with the caller's labels")
}

func TestCreateRefusesTheProvidersOwnLabel(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()

	control := testSpec()
	control.Labels = map[string]string{"bot.garam.sh/attachment": "main"}
	_, _, err := f.provider.Create(ctx, "two", control)
	require.NoError(t, err, "a caller's label under the provider's prefix is taken")

	spec := testSpec()
	spec.Labels = map[string]string{labelWorkspace: "another"}
	_, _, err = f.provider.Create(ctx, "one", spec)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid)
	_, err = f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "one", metav1.GetOptions{})
	assert.True(t, apierrors.IsNotFound(err), "nothing is made: %v", err)
}

func TestCreateRefusesAnImageThatRunsAsRoot(t *testing.T) {
	f := newFixture(t, false, false)
	f.kube.PrependReactor("create", "pods", func(action k8stesting.Action) (bool, runtime.Object, error) {
		pod := action.(k8stesting.CreateAction).GetObject().(*corev1.Pod).DeepCopy()
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: containerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
			Reason: "CreateContainerConfigError", Message: "container has runAsNonRoot and image will run as root (pod: \"one_workspaces(uid)\", container: workspace)",
		}}}}

		return true, pod, f.kube.Tracker().Create(corev1.SchemeGroupVersion.WithResource("pods"), pod, testNamespace)
	})

	_, created, err := f.provider.Create(t.Context(), "one", testSpec())

	require.ErrorIs(t, err, v1alpha1.ErrInvalid)
	assert.Contains(t, err.Error(), "runAsNonRoot")
	assert.False(t, created)
	_, err = f.provider.Get(t.Context(), "one")
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound, "a refused Create leaves nothing behind")
}

// legacyWorkspace makes a workspace and rewrites its objects to the keys the provider wrote before
// #2600, as a cluster that predates the rename holds it.
func legacyWorkspace(t *testing.T, f *fixture, name v1alpha1.Name) {
	t.Helper()
	ctx := t.Context()
	_, _, err := f.provider.Create(ctx, name, testSpec())
	require.NoError(t, err)
	claims := f.kube.CoreV1().PersistentVolumeClaims(testNamespace)
	claim, err := claims.Get(ctx, string(name), metav1.GetOptions{})
	require.NoError(t, err)
	claim.Labels = map[string]string{legacyLabelWorkspace: string(name)}
	claim.Annotations = map[string]string{
		legacyAnnotationSpec:    claim.Annotations[annotationSpec],
		legacyAnnotationDesired: claim.Annotations[annotationDesired],
	}
	_, err = claims.Update(ctx, claim, metav1.UpdateOptions{})
	require.NoError(t, err)
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, string(name), metav1.GetOptions{})
	require.NoError(t, err)
	pod.Labels = map[string]string{legacyLabelWorkspace: string(name)}
	_, err = f.kube.CoreV1().Pods(testNamespace).Update(ctx, pod, metav1.UpdateOptions{})
	require.NoError(t, err)
	policies := f.kube.NetworkingV1().NetworkPolicies(testNamespace)
	policy, err := policies.Get(ctx, string(name), metav1.GetOptions{})
	require.NoError(t, err)
	policy.Spec.PodSelector.MatchLabels = map[string]string{legacyLabelWorkspace: string(name)}
	_, err = policies.Update(ctx, policy, metav1.UpdateOptions{})
	require.NoError(t, err)
}

func TestCreateAdoptsAWorkspaceMadeUnderTheOldKeys(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	legacyWorkspace(t, f, "old")

	ws, created, err := f.provider.Create(ctx, "old", testSpec())
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, v1alpha1.Name("old"), ws.Name)

	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{labelWorkspace: "old"}, claim.Labels)
	assert.Equal(t, desiredRunning, claim.Annotations[annotationDesired])
	assert.NotEmpty(t, claim.Annotations[annotationSpec])
	assert.NotContains(t, claim.Annotations, legacyAnnotationSpec)
	assert.NotContains(t, claim.Annotations, legacyAnnotationDesired)
	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{labelWorkspace: "old"}, pod.Labels)
	policy, err := f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, workspaceLabels("old"), policy.Spec.PodSelector.MatchLabels)

	_, created, err = f.provider.Create(ctx, "old", testSpec())
	require.NoError(t, err)
	assert.False(t, created)
}

func TestListAdoptsWorkspacesMadeUnderTheOldKeys(t *testing.T) {
	f := newFixture(t, false, false)
	legacyWorkspace(t, f, "old")

	list, err := f.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, v1alpha1.Name("old"), list[0].Name)
}

func TestCreateStillRefusesAClaimOfAnotherCreator(t *testing.T) {
	for name, labels := range map[string]map[string]string{
		"no label":              nil,
		"old label of a name":   {legacyLabelWorkspace: "someone-else"},
		"new label of a name":   {labelWorkspace: "someone-else"},
		"unrelated label":       {"app": "other"},
		"old label, other name": {legacyLabelWorkspace: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, false, false)
			ctx := t.Context()
			foreign := &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{
				Name: "taken", Namespace: testNamespace, Labels: labels,
				Annotations: map[string]string{legacyAnnotationSpec: "{}"},
			}}
			_, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Create(ctx, foreign, metav1.CreateOptions{})
			require.NoError(t, err)

			_, _, err = f.provider.Create(ctx, "taken", testSpec())
			require.ErrorIs(t, err, v1alpha1.ErrConflict)
			assert.Contains(t, err.Error(), "another creator")

			got, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "taken", metav1.GetOptions{})
			require.NoError(t, err)
			assert.Equal(t, labels, got.Labels, "a foreign claim is left as it was")
		})
	}
}

func TestGet_APodTheClusterHasNoNodeForWaitsForRoomAndRepeatsNothingOfTheScheduler(t *testing.T) {
	for name, tt := range map[string]struct {
		conditions []corev1.PodCondition
		containers []corev1.ContainerStatus
		want       string
	}{
		"no node has room": {conditions: []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable,
			Message: "0/3 nodes are available: 3 Insufficient cpu, node worker-a",
		}}, want: v1alpha1.PendingNoRoom},
		"a scheduling gate": {conditions: []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonSchedulingGated, Message: "gated",
		}}, want: "starting"},
		"an image that is not pulled": {containers: []corev1.ContainerStatus{{
			Name: containerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}},
		}}, want: "ImagePullBackOff"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, false, false)
			_, _, err := f.provider.Create(t.Context(), "ws", testSpec())
			require.NoError(t, err)
			pod, err := f.kube.CoreV1().Pods(testNamespace).Get(t.Context(), "ws", metav1.GetOptions{})
			require.NoError(t, err)
			pod.Status = corev1.PodStatus{Phase: corev1.PodPending, Conditions: tt.conditions, ContainerStatuses: tt.containers}
			_, err = f.kube.CoreV1().Pods(testNamespace).UpdateStatus(t.Context(), pod, metav1.UpdateOptions{})
			require.NoError(t, err)

			got, err := f.provider.Get(t.Context(), "ws")
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhasePending, got.Status.Phase)
			assert.Equal(t, tt.want, got.Status.Reason)
		})
	}
}
