package sandboxworkspace

import (
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

var testResources = v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}

func testSpec() v1alpha1.Spec {
	return v1alpha1.Spec{Image: testImage, Resources: testResources, Ports: []uint16{conformance.EchoPort}}
}

// TestConformance runs interface 3's suite against the provider over the fake agent-sandbox API
// server, whose controller acts as agent-sandbox's does.
func TestConformance(t *testing.T) {
	p, _ := newTestProvider(t)
	conformance.Run(t, conformance.Subject{
		Provider:  p,
		Image:     testImage,
		Resources: testResources,
		Timeout:   5 * time.Second,
		// A binding names a route of the cluster, which the stand-in API server does not hold.
		BoundSecret: "conformance",
		Placeholder: routePlaceholder,
	})
}

// podSpecOf decodes the Pod spec of the Sandbox's template.
func podSpecOf(t *testing.T, sandbox *unstructured.Unstructured) corev1.PodSpec {
	t.Helper()
	raw, found, err := unstructured.NestedMap(sandbox.Object, "spec", "podTemplate", "spec")
	require.NoError(t, err)
	require.True(t, found, "the Sandbox has a pod template")
	var spec corev1.PodSpec
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(raw, &spec))

	return spec
}

func TestCreate_TheSandboxAsksForWhatTheSpecSays(t *testing.T) {
	p, f := newTestProvider(t)
	spec := testSpec()
	spec.Env = map[string]string{"B": "2", "A": "1"}
	spec.Labels = map[string]string{"bot.garam.sh/owner": "u1"}

	_, created, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.True(t, created)

	sandbox := f.sandbox(t, "ws")
	assert.Equal(t, modeRunning, modeOf(sandbox))
	assert.Equal(t, map[string]string{"bot.garam.sh/owner": "u1", labelWorkspace: "ws"}, sandbox.GetLabels())
	pod := podSpecOf(t, sandbox)
	require.NotNil(t, pod.RuntimeClassName)
	assert.Equal(t, testRuntimeClass, *pod.RuntimeClassName)
	require.Len(t, pod.Containers, 1)
	c := pod.Containers[0]
	assert.Equal(t, testImage, c.Image)
	assert.Equal(t, []corev1.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}}, c.Env)
	assert.Equal(t, int64(256<<20), c.Resources.Limits.Memory().Value())
	assert.Nil(t, c.LivenessProbe, "mvmd's admission refuses a probe")
	assert.Nil(t, c.ReadinessProbe)
	assert.Nil(t, c.StartupProbe)
	assert.Contains(t, c.VolumeMounts, corev1.VolumeMount{Name: dataClaim, MountPath: v1alpha1.DataPath})
	for _, v := range pod.Volumes {
		assert.NotEqual(t, dataClaim, v.Name, "agent-sandbox adds the claim's volume")
	}
	templates, _, _ := unstructured.NestedSlice(sandbox.Object, "spec", "volumeClaimTemplates")
	require.Len(t, templates, 1)
	storage, _, _ := unstructured.NestedString(templates[0].(map[string]any), "spec", "resources", "requests", "storage")
	assert.Equal(t, "1Gi", storage)
	assert.Equal(t, dataClaim, templates[0].(map[string]any)["metadata"].(map[string]any)["name"])
}

func TestCreate_TheClaimNamesTheStorageClassThePlaceSetsAndNoneWhereItSetsNone(t *testing.T) {
	for _, tc := range []struct {
		configured string
		want       []string
	}{
		{configured: "", want: nil},
		{configured: "keeps-files", want: []string{"keeps-files"}},
	} {
		p, f := newTestProvider(t)
		p.cfg.StorageClass = tc.configured
		_, _, err := p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err)

		claims, _, err := unstructured.NestedSlice(f.sandbox(t, "ws").Object, "spec", "volumeClaimTemplates")
		require.NoError(t, err)
		require.Len(t, claims, 1)
		class, found, err := unstructured.NestedString(claims[0].(map[string]any), "spec", "storageClassName")
		require.NoError(t, err)
		var got []string
		if found {
			got = []string{class}
		}
		assert.Equal(t, tc.want, got, "storageClass %q", tc.configured)
	}
}

func TestNew_RefusesAStorageClassWhereThePlaceCreatesNoClaim(t *testing.T) {
	cfg := Config{Rest: &rest.Config{Host: "https://cluster.example"}, Namespace: testNamespace, HelperImage: testHelper,
		RuntimeClass: testRuntimeClass, DataVolume: DataVolumeNone}
	_, err := New(cfg)
	require.NoError(t, err, "control: the same config without a StorageClass is taken")

	cfg.StorageClass = "keeps-files"
	_, err = New(cfg)
	require.ErrorContains(t, err, "creates no claim")

	cfg.DataVolume = DataVolumeClaim
	_, err = New(cfg)
	require.NoError(t, err)
}

func TestCreate_AWorkspaceWithoutADataClaimHasNoClaimTemplateAndAnEmptyDirAtTheDataPath(t *testing.T) {
	sandboxOf := func(t *testing.T, volume DataVolume) *unstructured.Unstructured {
		t.Helper()
		f := newFakeCluster(t)
		p := newProvider(Config{Namespace: testNamespace, HelperImage: testHelper, RuntimeClass: testRuntimeClass, DataVolume: volume}, f.dynamic, f)
		_, _, err := p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err)

		return f.sandbox(t, "ws")
	}
	mountNames := func(t *testing.T, sandbox *unstructured.Unstructured) []string {
		t.Helper()
		var names []string
		for _, m := range podSpecOf(t, sandbox).Containers[0].VolumeMounts {
			names = append(names, m.Name)
		}

		return names
	}

	none := sandboxOf(t, DataVolumeNone)
	_, found, _ := unstructured.NestedSlice(none.Object, "spec", "volumeClaimTemplates")
	assert.False(t, found, "a claim a node cannot provision holds the Pod back")
	assert.Equal(t, []string{scratchVolume, podguest.HelperVolume}, mountNames(t, none))
	assert.Contains(t, podSpecOf(t, none).Containers[0].VolumeMounts, corev1.VolumeMount{Name: scratchVolume, MountPath: v1alpha1.DataPath},
		"an image with no /workspace, or a root-owned one, leaves the non-root helper nowhere to write")
	var scratch *corev1.Volume
	for i, v := range podSpecOf(t, none).Volumes {
		if v.Name == scratchVolume {
			scratch = &podSpecOf(t, none).Volumes[i]
		}
	}
	require.NotNil(t, scratch)
	require.NotNil(t, scratch.EmptyDir)
	assert.Empty(t, scratch.EmptyDir.Medium, "the data is the VM's disk, not its memory")
	require.NotNil(t, scratch.EmptyDir.SizeLimit)
	assert.Equal(t, int64(1<<30), scratch.EmptyDir.SizeLimit.Value(), "the volume holds the disk asked")
	assert.Nil(t, podSpecOf(t, none).SecurityContext.FSGroup, "the runtime opens the volume to every uid; no group is asked for")
	container := podSpecOf(t, none).Containers[0].SecurityContext
	assert.True(t, *container.RunAsNonRoot)
	assert.False(t, *container.AllowPrivilegeEscalation)
	assert.Equal(t, []corev1.Capability{"ALL"}, container.Capabilities.Drop)
	noneLimits := podSpecOf(t, none).Containers[0].Resources
	assert.Equal(t, int64(1<<30), noneLimits.Limits.StorageEphemeral().Value(), "the runtime reads the root disk's size from the limit")
	assert.True(t, noneLimits.Requests.StorageEphemeral().IsZero(), "a request would be held against the node's capacity")

	for _, volume := range []DataVolume{"", DataVolumeClaim} {
		claimed := sandboxOf(t, volume)
		for _, v := range podSpecOf(t, claimed).Volumes {
			assert.Nil(t, v.EmptyDir, "volume %q: the claim holds the data, no emptyDir", volume)
		}
		templates, _, _ := unstructured.NestedSlice(claimed.Object, "spec", "volumeClaimTemplates")
		assert.Len(t, templates, 1, "volume %q", volume)
		assert.Equal(t, []string{dataClaim, podguest.HelperVolume}, mountNames(t, claimed), "volume %q", volume)
		assert.True(t, podSpecOf(t, claimed).Containers[0].Resources.Limits.StorageEphemeral().IsZero(), "volume %q: the claim holds the disk", volume)
	}
}

func TestCreate_HoldsTheHelperAsAnImageVolumeAndNoInitContainer(t *testing.T) {
	f := newFakeCluster(t)
	p := newProvider(Config{Namespace: testNamespace, HelperImage: testHelper}, f.dynamic, f)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)

	spec := podSpecOf(t, f.sandbox(t, "ws"))

	assert.Empty(t, spec.InitContainers, "a cluster that announces no multi-container refuses an init container")
	require.Len(t, spec.Volumes, 1)
	assert.Equal(t, podguest.HelperVolume, spec.Volumes[0].Name)
	require.NotNil(t, spec.Volumes[0].Image)
	assert.Equal(t, testHelper, spec.Volumes[0].Image.Reference)
	assert.Regexp(t, `@sha256:[0-9a-f]{64}$`, spec.Volumes[0].Image.Reference, "the image volume is pinned by digest, never a tag")
	assert.Len(t, spec.Containers, 1)
}

func TestCreate_PinsThePodToTheNodesThePlaceNames(t *testing.T) {
	affinityOf := func(t *testing.T, nodes []string) *corev1.Affinity {
		t.Helper()
		f := newFakeCluster(t)
		p := newProvider(Config{Namespace: testNamespace, HelperImage: testHelper, Nodes: nodes}, f.dynamic, f)
		_, _, err := p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err)

		return podSpecOf(t, f.sandbox(t, "ws")).Affinity
	}

	affinity := affinityOf(t, []string{"bot-1", "bot-2"})
	require.NotNil(t, affinity)
	terms := affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
	require.Len(t, terms, 1)
	assert.Equal(t, []corev1.NodeSelectorRequirement{{Key: corev1.LabelHostname, Operator: corev1.NodeSelectorOpIn, Values: []string{"bot-1", "bot-2"}}}, terms[0].MatchExpressions)

	assert.Nil(t, affinityOf(t, nil), "a place that names no node leaves the Pod to the RuntimeClass")
}

func TestCreate_NamesThePlacesRuntimeClass(t *testing.T) {
	f := newFakeCluster(t)
	p := newProvider(Config{Namespace: testNamespace, HelperImage: testHelper, RuntimeClass: "other-class"}, f.dynamic, f)

	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	assert.Equal(t, "other-class", *podSpecOf(t, f.sandbox(t, "ws")).RuntimeClassName)
}

func TestCreate_RefusesWhatTheProviderDoesNotServe(t *testing.T) {
	p, f := newTestProvider(t)
	cases := map[string]func(*v1alpha1.Spec){
		"egress rules": func(s *v1alpha1.Spec) {
			s.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: v1alpha1.ProtocolTCP}}
		},
		"socket directories":  func(s *v1alpha1.Spec) { s.SocketDirs = []v1alpha1.SocketDir{{Host: "/run/a", Path: "/run/a"}} },
		"a snapshot to start": func(s *v1alpha1.Spec) { s.FromSnapshot = "snap" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			spec := testSpec()
			mutate(&spec)
			_, _, err := p.Create(t.Context(), "ws", spec)
			assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
		})
	}
	spec := testSpec()
	spec.Labels = map[string]string{labelWorkspace: "other"}
	_, _, err := p.Create(t.Context(), "ws", spec)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "the provider's own label is refused")
	spec = testSpec()
	spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: "x", Secret: "anthropic"}}
	_, _, err = p.Create(t.Context(), "ws", spec)
	assert.ErrorIs(t, err, v1alpha1.ErrInvalid, "a placeholder other than the route's own is refused")

	_, err = f.dynamic.Tracker().Get(sandboxes, testNamespace, "ws")
	assert.Error(t, err, "no refused Create made a Sandbox")
}

// TestCreate_TheClustersLimitHoldsTheCreateUntilASlotFrees holds that the place's webhook refusing a
// create at the cluster's workspace cap (429 machine-limit, mvmd#1079) is answered as waiting
// (interface 3's ErrMachineLimit), makes no Sandbox, and that the same create starts by itself once a
// slot frees (#2869).
func TestCreate_TheClustersLimitHoldsTheCreateUntilASlotFrees(t *testing.T) {
	p, f := newTestProvider(t)
	// full is the cluster holding the workspaces it allows at most: a create the webhook refuses with
	// its 429. While it is not full the create falls through to the fake API server, as it does when
	// a slot frees.
	full := true
	f.dynamic.PrependReactor("create", "sandboxes", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if !full {
			return false, nil, nil
		}
		return true, nil, &apierrors.StatusError{ErrStatus: metav1.Status{
			TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"},
			Status:   metav1.StatusFailure,
			Reason:   metav1.StatusReason("machine-limit"),
			Code:     429,
			Message:  "the cluster holds the workspaces it allows at most",
		}}
	})

	_, created, err := p.Create(t.Context(), "ws", testSpec())
	require.Error(t, err)
	assert.ErrorIs(t, err, v1alpha1.ErrMachineLimit)
	assert.False(t, created)
	_, err = f.dynamic.Tracker().Get(sandboxes, testNamespace, "ws")
	assert.Error(t, err, "the held create made no Sandbox")

	full = false
	_, created, err = p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	assert.True(t, created, "the create starts by itself when a slot frees")
	assert.Equal(t, modeRunning, modeOf(f.sandbox(t, "ws")))
}

// TestCreate_OtherRefusalsAreNotTheClustersLimit holds that only the cluster's own cap puts a create
// into waiting: another 429, the machine-limit reason under another code, and every other failure are
// errors, not the wait (#2869).
func TestCreate_OtherRefusalsAreNotTheClustersLimit(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"another 429", &apierrors.StatusError{ErrStatus: metav1.Status{
			TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"},
			Status:   metav1.StatusFailure,
			Reason:   metav1.StatusReason("temporarily_unavailable"),
			Code:     429,
		}}},
		{"the machine-limit reason under another code", &apierrors.StatusError{ErrStatus: metav1.Status{
			TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"},
			Status:   metav1.StatusFailure,
			Reason:   metav1.StatusReason("machine-limit"),
			Code:     500,
		}}},
		{"a failure that is no status", errors.New("the node is unreachable")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newTestProvider(t)
			f.dynamic.PrependReactor("create", "sandboxes",
				func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, tt.err })

			_, created, err := p.Create(t.Context(), "ws", testSpec())
			require.Error(t, err)
			assert.NotErrorIs(t, err, v1alpha1.ErrMachineLimit, "only the cluster's cap is the wait")
			assert.False(t, created)
			_, err = f.dynamic.Tracker().Get(sandboxes, testNamespace, "ws")
			assert.Error(t, err, "the refused create made no Sandbox")
		})
	}
}

func TestASandboxAnotherCreatorMadeIsNotTheProviders(t *testing.T) {
	p, f := newTestProvider(t)
	other := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "agents.x-k8s.io/v1beta1", "kind": "Sandbox",
		"spec": map[string]any{"podTemplate": map[string]any{"spec": map[string]any{}}},
	}}
	other.SetName("ws")
	other.SetNamespace(testNamespace)
	_, err := f.dynamic.Resource(sandboxes).Namespace(testNamespace).Create(t.Context(), other, metav1.CreateOptions{})
	require.NoError(t, err)

	_, _, err = p.Create(t.Context(), "ws", testSpec())
	assert.ErrorIs(t, err, v1alpha1.ErrConflict)
	_, err = p.Get(t.Context(), "ws")
	assert.ErrorIs(t, err, v1alpha1.ErrNotFound)
	list, err := p.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, list)
	require.NoError(t, p.Delete(t.Context(), "ws"))
	f.sandbox(t, "ws") // still there
}

func TestCreate_ReplacesTheWorkloadThroughASuspendAndKeepsTheClaim(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.WriteFile(t.Context(), "ws", "/workspace/kept", []byte("data")))

	next := testSpec()
	next.Image = "registry.example/next@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	next.Labels = map[string]string{"bot.garam.sh/owner": "u2"}
	ws, created, err := p.Create(t.Context(), "ws", next)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
	assert.Equal(t, next.Image, f.pods["ws"].image, "agent-sandbox made the Pod again from the new template")
	assert.Equal(t, []byte("data"), f.claims["data-ws"]["/workspace/kept"], "the claim is kept")
	sandbox := f.sandbox(t, "ws")
	assert.Equal(t, modeRunning, modeOf(sandbox))
	assert.Equal(t, map[string]string{"bot.garam.sh/owner": "u2", labelWorkspace: "ws"}, sandbox.GetLabels())
}

func TestCreate_AReplaceAcrossDataVolumesIsRefusedAndTheSandboxIsLeftAsItIs(t *testing.T) {
	next := testSpec()
	next.Image = "registry.example/next@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	for _, tc := range []struct{ made, set DataVolume }{
		{made: DataVolumeNone, set: DataVolumeClaim},
		{made: DataVolumeClaim, set: DataVolumeNone},
	} {
		p, f := newTestProvider(t)
		p.cfg.DataVolume = tc.made
		_, _, err := p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err)
		before, pod := f.sandbox(t, "ws"), f.pods["ws"]
		p.cfg.DataVolume = tc.set

		_, _, err = p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err, "%s to %s: the same spec is the same workspace, which keeps running", tc.made, tc.set)
		_, _, err = p.Create(t.Context(), "ws", next)
		require.ErrorIs(t, err, v1alpha1.ErrUnsupported, "%s to %s", tc.made, tc.set)
		assert.ErrorContains(t, err, fmt.Sprintf("set data volume %q back", tc.made))
		assert.Equal(t, before, f.sandbox(t, "ws"), "%s to %s: the Sandbox is not written", tc.made, tc.set)
		assert.Same(t, pod, f.pods["ws"], "%s to %s: its Pod is not ended", tc.made, tc.set)

		// Control: with the data volume set back, the same spec replaces the workload.
		p.cfg.DataVolume = tc.made
		_, _, err = p.Create(t.Context(), "ws", next)
		require.NoError(t, err)
		assert.Equal(t, next.Image, f.pods["ws"].image)
	}
}

// The claim is collected with its Sandbox, so what keeps a workspace's files is that nothing but
// Delete deletes the Sandbox.
func TestProvider_OnlyDeleteDeletesTheSandboxAndTheClaimWithIt(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.WriteFile(t.Context(), "ws", "/workspace/kept", []byte("data")))
	deletes := func() int {
		count := 0
		for _, action := range f.dynamic.Actions() {
			if action.GetResource() == sandboxes && strings.HasPrefix(action.GetVerb(), "delete") {
				count++
			}
		}
		return count
	}

	image, env, resources := testSpec(), testSpec(), testSpec()
	image.Image = "registry.example/next@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	env.Env = map[string]string{"A": "b"}
	resources.Resources.CPU, resources.Resources.MemoryBytes = resources.Resources.CPU*2, resources.Resources.MemoryBytes*2
	for _, spec := range []v1alpha1.Spec{image, env, resources} {
		_, _, err = p.Create(t.Context(), "ws", spec)
		require.NoError(t, err)
		_, err = p.Stop(t.Context(), "ws", 0)
		require.NoError(t, err)
		_, err = p.Start(t.Context(), "ws")
		require.NoError(t, err)
	}
	disk := resources
	disk.Resources.DiskBytes *= 2
	_, _, err = p.Create(t.Context(), "ws", disk)
	require.ErrorIs(t, err, v1alpha1.ErrConflict, "another disk is refused, not a new claim")
	assert.Zero(t, deletes())
	assert.Equal(t, []byte("data"), f.claims["data-ws"]["/workspace/kept"])

	// Control: Delete does delete it, and the claim goes with it.
	require.NoError(t, p.Delete(t.Context(), "ws"))
	assert.Equal(t, 1, deletes())
	assert.NotContains(t, f.claims, "data-ws")
}

// holdSnapshot records a suspend snapshot on the Sandbox ws, as the node's agent does.
func holdSnapshot(t *testing.T, f *fakeCluster, snapshot string) {
	t.Helper()
	sandbox := f.sandbox(t, "ws")
	annotations := sandbox.GetAnnotations()
	annotations[annotationSuspendSnapshot] = snapshot
	sandbox.SetAnnotations(annotations)
	_, err := f.dynamic.Resource(sandboxes).Namespace(testNamespace).Update(t.Context(), sandbox, metav1.UpdateOptions{})
	require.NoError(t, err)
}

func TestCreate_AReplaceThatChangesTheTemplateDropsTheSuspendSnapshot(t *testing.T) {
	changes := map[string]func(*v1alpha1.Spec){
		"the image": func(s *v1alpha1.Spec) {
			s.Image = "registry.example/next@sha256:3333333333333333333333333333333333333333333333333333333333333333"
		},
		"the CPU":                     func(s *v1alpha1.Spec) { s.Resources.CPU = 2 },
		"the memory":                  func(s *v1alpha1.Spec) { s.Resources.MemoryBytes = 512 << 20 },
		"a variable's value":          func(s *v1alpha1.Spec) { s.Env = map[string]string{"A": "c"} },
		"the last variable's removal": func(s *v1alpha1.Spec) { s.Env = nil },
		"the last port's removal":     func(s *v1alpha1.Spec) { s.Ports = nil },
		"a label's removal":           func(s *v1alpha1.Spec) { s.Labels = nil },
	}
	for what, change := range changes {
		t.Run(what, func(t *testing.T) {
			p, f := newTestProvider(t)
			spec := testSpec()
			spec.Env = map[string]string{"A": "b"}
			spec.Labels = map[string]string{"team": "a"}
			_, _, err := p.Create(t.Context(), "ws", spec)
			require.NoError(t, err)
			holdSnapshot(t, f, `{"snapshotId":"s"}`)

			change(&spec)
			_, _, err = p.Create(t.Context(), "ws", spec)
			require.NoError(t, err)

			assert.NotContains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot)
		})
	}
}

func TestCreate_ASnapshotTheNodeTakesAsTheOldPodEndsIsDroppedWhereTheTemplateChanges(t *testing.T) {
	p, f := newTestProvider(t)
	spec := testSpec()
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	f.snapshotOnSuspend = `{"snapshotId":"s"}`

	spec.Resources.MemoryBytes = 512 << 20
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)

	assert.NotContains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot)
}

// Under data volume none the snapshot is the only copy of the files.
func TestCreate_WithoutADataClaimOnlyAChangedImageDropsTheSuspendSnapshot(t *testing.T) {
	p, f := newTestProvider(t)
	p.cfg.DataVolume = DataVolumeNone
	spec := testSpec()
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	holdSnapshot(t, f, `{"snapshotId":"s"}`)

	spec.Resources.CPU = 2
	spec.Resources.MemoryBytes = 512 << 20
	spec.Env = map[string]string{"A": "b"}
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Contains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "a new size and environment keep the files")

	spec.Image = "registry.example/next@sha256:3333333333333333333333333333333333333333333333333333333333333333"
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.NotContains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "the node refuses other images")
}

// The API server's defaults, what others add and the affinity MICA sets are not changes.
func TestCreate_AReplaceThatLeavesTheTemplateKeepsTheSuspendSnapshot(t *testing.T) {
	p, f := newTestProvider(t)
	p.cfg.Nodes = []string{"node-1", "node-2"}
	spec := testSpec()
	spec.Env = map[string]string{"A": "b"}
	spec.GatewayHosts = []string{"a.example:443"}
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)

	sandbox := f.sandbox(t, "ws")
	template, _, err := unstructured.NestedMap(sandbox.Object, "spec", "podTemplate")
	require.NoError(t, err)
	pod := template["spec"].(map[string]any)
	pod["dnsPolicy"] = "ClusterFirst"
	pod["schedulerName"] = "default-scheduler"
	pod["affinity"] = map[string]any{"nodeAffinity": map[string]any{"requiredDuringSchedulingIgnoredDuringExecution": map[string]any{
		"nodeSelectorTerms": []any{map[string]any{"matchExpressions": []any{
			map[string]any{"key": "kubernetes.io/hostname", "operator": "In", "values": []any{"node-1"}},
		}}},
	}}}
	container := pod["containers"].([]any)[0].(map[string]any)
	container["imagePullPolicy"] = "IfNotPresent"
	container["terminationMessagePath"] = "/dev/termination-log"
	pod["volumes"].([]any)[0].(map[string]any)["defaulted"] = "yes"
	template["metadata"].(map[string]any)["labels"].(map[string]any)["added-by-another"] = "yes"
	require.NoError(t, unstructured.SetNestedMap(sandbox.Object, template, "spec", "podTemplate"))
	_, err = f.dynamic.Resource(sandboxes).Namespace(testNamespace).Update(t.Context(), sandbox, metav1.UpdateOptions{})
	require.NoError(t, err)
	holdSnapshot(t, f, `{"snapshotId":"s"}`)

	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Contains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "the same spec")

	spec.GatewayHosts = []string{"b.example:443"}
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Contains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "other hosts change the policy and no template")
}

func TestCreate_ASnapshotTheNodeTookOfOtherImagesAfterTheReplaceIsDroppedByTheNextCreateAndOneOfTheSameIsKept(t *testing.T) {
	p, f := newTestProvider(t)
	spec := testSpec()
	_, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	hold := func(snapshot string) {
		t.Helper()
		sandbox := f.sandbox(t, "ws")
		sandbox.SetAnnotations(map[string]string{annotationSpec: sandbox.GetAnnotations()[annotationSpec], annotationSuspendSnapshot: snapshot})
		_, err := f.dynamic.Resource(sandboxes).Namespace(testNamespace).Update(t.Context(), sandbox, metav1.UpdateOptions{})
		require.NoError(t, err)
	}
	digest := spec.Image[strings.LastIndex(spec.Image, "sha256:"):]

	hold(`{"snapshotId":"s","images":{"` + containerName + `":"` + digest + `"}}`)
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Contains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "a snapshot of the template's images stays")

	hold(`{"snapshotId":"s","images":{"` + containerName + `":"sha256:4444444444444444444444444444444444444444444444444444444444444444"}}`)
	_, _, err = p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.NotContains(t, annotationsOf(t, f, "ws"), annotationSuspendSnapshot, "one of other images is dropped though the spec is the same")
}

func TestCreate_AReplaceWhosePodDoesNotEndFailsWithinItsTimeout(t *testing.T) {
	p, f := newTestProvider(t)
	p.cfg.SettleTimeout = 50 * time.Millisecond
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	f.paused = true

	next := testSpec()
	next.Env = map[string]string{"A": "1"}
	_, _, err = p.Create(t.Context(), "ws", next)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not end")
	assert.Equal(t, modeSuspended, modeOf(f.sandbox(t, "ws")), "the Sandbox is left suspended, for a Start or another Create")
}

func TestExec_ReachesThePodAWarmPoolGaveTheSandbox(t *testing.T) {
	p, f := newTestProvider(t)
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	sandbox := f.sandbox(t, "ws").DeepCopy()
	annotations := sandbox.GetAnnotations()
	annotations[annotationPodName] = "warm-1"
	sandbox.SetAnnotations(annotations)
	require.NoError(t, f.dynamic.Tracker().Update(sandboxes, sandbox, testNamespace))
	f.pods["warm-1"] = f.pods["ws"]
	delete(f.pods, "ws")

	res, err := p.Exec(t.Context(), "ws", v1alpha1.ExecRequest{Command: []string{"true"}})
	require.NoError(t, err)
	assert.Zero(t, res.ExitCode)
}

// condition is a Sandbox condition as agent-sandbox writes it.
func condition(kind, status, reason string, gen int64) any {
	return map[string]any{"type": kind, "status": status, "reason": reason, "message": "", "observedGeneration": gen, "lastTransitionTime": "2026-12-16T00:00:00Z"}
}

func TestStatusOf(t *testing.T) {
	sandbox := func(mode string, gen int64, conditions ...any) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]any{
			"spec":   map[string]any{"operatingMode": mode},
			"status": map[string]any{"conditions": conditions},
		}}
		u.SetGeneration(gen)
		return u
	}
	deleting := sandbox(modeRunning, 1, condition(conditionReady, "True", "DependenciesReady", 1))
	deleting.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})

	for name, tc := range map[string]struct {
		sandbox *unstructured.Unstructured
		want    v1alpha1.Status
	}{
		"ready is running": {
			sandbox(modeRunning, 2, condition(conditionReady, "True", "DependenciesReady", 2)),
			v1alpha1.Status{Phase: v1alpha1.PhaseRunning},
		},
		"ready for an earlier generation is pending": {
			sandbox(modeRunning, 3, condition(conditionReady, "True", "DependenciesReady", 2)),
			v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "agent-sandbox has not reported on it yet"},
		},
		"not ready is pending with its reason": {
			sandbox(modeRunning, 1, condition(conditionReady, "False", "DependenciesNotReady", 1)),
			v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "DependenciesNotReady"},
		},
		"a failed Pod is failed": {
			sandbox(modeRunning, 1, condition(conditionReady, "False", "DependenciesNotReady", 1), condition(conditionFinished, "True", reasonPodFailed, 1)),
			v1alpha1.Status{Phase: v1alpha1.PhaseFailed, Reason: reasonPodFailed},
		},
		"suspended is stopped": {
			sandbox(modeSuspended, 2, condition(conditionSuspended, "True", "PodTerminated", 2)),
			v1alpha1.Status{Phase: v1alpha1.PhaseStopped},
		},
		"suspending is stopping": {
			sandbox(modeSuspended, 2, condition(conditionSuspended, "False", "PodTerminating", 2)),
			v1alpha1.Status{Phase: v1alpha1.PhaseStopping},
		},
		"suspended for an earlier generation, asked to run, is pending": {
			sandbox(modeRunning, 3, condition(conditionSuspended, "True", "PodTerminated", 2)),
			v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "agent-sandbox has not reported on it yet"},
		},
		"deleting is stopping": {deleting, v1alpha1.Status{Phase: v1alpha1.PhaseStopping, Reason: "deleting"}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, statusOf(tc.sandbox))
		})
	}
}

func TestAFailingPodIsFailedAndRefusesGuestCalls(t *testing.T) {
	p, _ := newTestProvider(t)
	spec := testSpec()
	spec.Image = failingImage
	ws, _, err := p.Create(t.Context(), "ws", spec)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseFailed, ws.Status.Phase)
	assert.Equal(t, "PodFailed Pod failed", ws.Status.Reason)
	_, err = p.Exec(t.Context(), "ws", v1alpha1.ExecRequest{Command: []string{"true"}})
	assert.ErrorIs(t, err, v1alpha1.ErrNotRunning)
}

func TestNew_RefusesAConfigWithoutWhatItNeeds(t *testing.T) {
	_, err := New(Config{Namespace: testNamespace, HelperImage: testHelper})
	assert.Error(t, err, "no rest config")
	_, err = New(Config{Namespace: testNamespace, HelperImage: "helper:latest"})
	assert.Error(t, err, "a helper by tag")
	_, err = New(Config{Rest: &rest.Config{}, Namespace: testNamespace, HelperImage: testHelper, RuntimeClass: testRuntimeClass, DataVolume: "pvc"})
	assert.ErrorContains(t, err, "data volume")
	_, err = New(Config{Rest: &rest.Config{}, Namespace: testNamespace, HelperImage: testHelper})
	assert.ErrorContains(t, err, "RuntimeClass is required", "garam names no RuntimeClass of its own")
}

func TestGet_APendingSandboxWhosePodTheClusterHasNoNodeForWaitsForRoom(t *testing.T) {
	const warmPod = "pool-abc"
	unschedulable := corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{
		Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable,
		Message: "0/3 nodes are available: 3 Insufficient cpu, node worker-a",
	}}}
	pending := []any{condition("Ready", "False", "DependenciesNotReady", 1)}
	pod := func(name string, status corev1.PodStatus) *corev1.Pod {
		return &corev1.Pod{Namespace: testNamespace, Name: name, Status: status}
	}
	get := func(t *testing.T, conditions []any, annotations map[string]string, pods ...runtime.Object) v1alpha1.Status {
		t.Helper()
		p, f := newTestProvider(t)
		p.kube = fake.NewClientset(pods...)
		f.paused = true
		_, _, _ = p.Create(t.Context(), "ws", testSpec())
		sandbox := f.sandbox(t, "ws")
		sandbox.SetAnnotations(mergedWith(sandbox.GetAnnotations(), annotations))
		require.NoError(t, unstructured.SetNestedSlice(sandbox.Object, conditions, "status", "conditions"))
		require.NoError(t, f.dynamic.Tracker().Update(sandboxes, sandbox, testNamespace))
		got, err := p.Get(t.Context(), "ws")
		require.NoError(t, err)

		return got.Status
	}

	assert.Equal(t, v1alpha1.PendingNoRoom, get(t, pending, nil, pod("ws", unschedulable)).Reason)
	assert.Equal(t, v1alpha1.PendingNoRoom, get(t, pending, map[string]string{annotationPodName: warmPod}, pod(warmPod, unschedulable)).Reason)
	own := get(t, pending, nil)
	assert.Equal(t, v1alpha1.PhasePending, own.Phase, "control: it is pending")
	assert.NotEqual(t, v1alpha1.PendingNoRoom, own.Reason, "a Pod not made yet")
	assert.Equal(t, own, get(t, pending, nil, pod("ws", corev1.PodStatus{Phase: corev1.PodPending})), "a Pod that waits for another reason")
	running := get(t, []any{condition("Ready", "True", "DependenciesReady", 1)}, nil, pod("ws", unschedulable))
	assert.NotEqual(t, v1alpha1.PendingNoRoom, running.Reason, "a workspace that does not wait")
}

func mergedWith(a, b map[string]string) map[string]string {
	all := map[string]string{}
	maps.Copy(all, a)
	maps.Copy(all, b)

	return all
}

func TestEnded_IsSaidOnceAgentSandboxAndTheAPIServerBothKnowThePodGone(t *testing.T) {
	pod := &corev1.Pod{Namespace: testNamespace, Name: "ws"}
	suspended := func(status string, generation int64) []any {
		return []any{condition(conditionSuspended, status, "PodTerminated", generation)}
	}
	ended := func(t *testing.T, conditions []any, pods ...runtime.Object) bool {
		t.Helper()
		p, f := newTestProvider(t)
		p.kube = fake.NewClientset(pods...)
		_, _, err := p.Create(t.Context(), "ws", testSpec())
		require.NoError(t, err)
		_, err = p.Stop(t.Context(), "ws", 0)
		require.NoError(t, err)
		if conditions != nil {
			sandbox := f.sandbox(t, "ws")
			require.NoError(t, unstructured.SetNestedSlice(sandbox.Object, conditions, "status", "conditions"))
			require.NoError(t, f.dynamic.Tracker().Update(sandboxes, sandbox, testNamespace))
		}
		got, err := p.Ended(t.Context(), "ws")
		require.NoError(t, err)

		return got
	}
	assert.True(t, ended(t, nil))
	assert.False(t, ended(t, nil, pod), "its Pod is there, as one on a node that does not answer is")
	assert.False(t, ended(t, suspended("False", 2)))
	assert.False(t, ended(t, suspended("True", 1)), "said of the Sandbox as it was before")

	p, _ := newTestProvider(t)
	p.kube = fake.NewClientset()
	_, _, err := p.Create(t.Context(), "ws", testSpec())
	require.NoError(t, err)
	got, err := p.Ended(t.Context(), "ws")
	require.NoError(t, err)
	assert.False(t, got, "it runs, with its Pod not made yet")
}
