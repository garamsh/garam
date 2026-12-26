package sandboxworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const (
	testNamespace = "workspaces"
	testHelper    = "registry.example/helper@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	testImage     = "registry.example/image@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	// failingImage is an image whose Pod fails and is not made again.
	failingImage = "registry.example/fails@sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// fakeCluster is an API server serving agent-sandbox's Sandbox, with agent-sandbox's controller as it
// acts on one (v1.0.14, controllers/sandbox_controller.go): a claim data-<name> from the claim
// template, made once and owned by the Sandbox; a Pod of the Sandbox's name made from podTemplate
// only when it has none, so a template change reaches no running Pod; Suspended ends the Pod and
// keeps the claim; deleting the Sandbox deletes both; and conditions computed for the generation,
// which rises with each change of spec. Its guest is the conformance image (../../api/workspace/
// v1alpha1/conformance.md) in that Pod, with the file helper, and its data volume is the claim's.
type fakeCluster struct {
	dynamic *dynamicfake.FakeDynamicClient

	mu sync.Mutex
	// claims holds each claim's files, by path.
	claims map[string]map[string][]byte
	pods   map[string]*fakePod
	// paused leaves Sandboxes as they are written, unreconciled: a controller that has not yet seen
	// a change.
	paused bool
	// snapshotOnSuspend is the suspend snapshot the node records as it ends a Pod, none where empty.
	snapshotOnSuspend string
}

type fakePod struct {
	image string
	claim string
	root  map[string][]byte
}

func newFakeCluster(t *testing.T) *fakeCluster {
	t.Helper()
	f := &fakeCluster{claims: map[string]map[string][]byte{}, pods: map[string]*fakePod{}}
	f.dynamic = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		sandboxes: "SandboxList", egressPolicies: "EgressPolicyList"})
	f.dynamic.PrependReactor("*", "sandboxes", f.react)

	return f
}

// testRuntimeClass is the RuntimeClass the test providers are configured with.
const testRuntimeClass = "test-runtime-class"

// newTestProvider returns a provider over a new fake cluster.
func newTestProvider(t *testing.T) (*Provider, *fakeCluster) {
	t.Helper()
	f := newFakeCluster(t)
	p := newProvider(Config{Namespace: testNamespace, HelperImage: testHelper, RuntimeClass: testRuntimeClass, SettleTimeout: 2 * time.Second}, f.dynamic, f)
	p.pollEvery = 1

	return p, f
}

// react applies a write to the tracker, as the API server does, raises the generation where the
// spec changed, and runs the controller on what it wrote.
func (f *fakeCluster) react(action k8stesting.Action) (bool, runtime.Object, error) {
	tracker := f.dynamic.Tracker()
	switch action.GetVerb() {
	case "create", "update", "patch", "delete":
	default:
		return false, nil, nil
	}
	ns := action.GetNamespace()
	var before *unstructured.Unstructured
	if name := objectName(action); name != "" {
		if old, err := tracker.Get(sandboxes, ns, name); err == nil {
			before = old.(*unstructured.Unstructured).DeepCopy()
		}
	}
	if create, ok := action.(k8stesting.CreateAction); ok {
		create.GetObject().(*unstructured.Unstructured).SetGeneration(1)
	}
	handled, obj, err := k8stesting.ObjectReaction(tracker)(action)
	if err != nil || action.GetVerb() == "delete" {
		if err == nil && before != nil {
			f.collect(before.GetName())
		}
		return handled, obj, err
	}
	sandbox := obj.(*unstructured.Unstructured).DeepCopy()
	if before != nil {
		sandbox.SetGeneration(before.GetGeneration())
		if !equality.Semantic.DeepEqual(before.Object["spec"], sandbox.Object["spec"]) {
			sandbox.SetGeneration(before.GetGeneration() + 1)
		}
	}
	f.mu.Lock()
	if !f.paused {
		f.reconcile(sandbox)
	}
	f.mu.Unlock()
	if err := tracker.Update(sandboxes, sandbox, ns); err != nil {
		return true, nil, err
	}

	return true, sandbox, nil
}

func objectName(action k8stesting.Action) string {
	switch a := action.(type) {
	// CreateAction and UpdateAction are the same interface, so one case holds both.
	case k8stesting.CreateAction:
		return a.GetObject().(*unstructured.Unstructured).GetName()
	case k8stesting.PatchAction:
		return a.GetName()
	case k8stesting.DeleteAction:
		return a.GetName()
	}

	return ""
}

// collect is the garbage collector: a deleted Sandbox's Pod and claim go with it.
func (f *fakeCluster) collect(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pods, name)
	delete(f.claims, "data-"+name)
}

// reconcile is agent-sandbox's controller on sandbox, its conditions written into it.
func (f *fakeCluster) reconcile(sandbox *unstructured.Unstructured) {
	name := sandbox.GetName()
	claim := "data-" + name
	if _, ok := f.claims[claim]; !ok {
		f.claims[claim] = map[string][]byte{}
	}
	gen := sandbox.GetGeneration()
	var conditions []metav1.Condition
	if modeOf(sandbox) == modeSuspended {
		if f.pods[name] != nil && f.snapshotOnSuspend != "" {
			annotations := sandbox.GetAnnotations()
			annotations[annotationSuspendSnapshot] = f.snapshotOnSuspend
			sandbox.SetAnnotations(annotations)
		}
		delete(f.pods, name)
		conditions = []metav1.Condition{
			{Type: conditionReady, Status: metav1.ConditionFalse, Reason: "SandboxSuspended", Message: "Sandbox is suspended"},
			{Type: conditionSuspended, Status: metav1.ConditionTrue, Reason: "PodTerminated"},
		}
	} else {
		pod := f.pods[name]
		if pod == nil {
			containers, _, _ := unstructured.NestedSlice(sandbox.Object, "spec", "podTemplate", "spec", "containers")
			var image string
			if len(containers) > 0 {
				image, _, _ = unstructured.NestedString(containers[0].(map[string]any), "image")
			}
			pod = &fakePod{image: image, claim: claim, root: map[string][]byte{}}
			f.pods[name] = pod
		}
		if pod.image == failingImage {
			conditions = []metav1.Condition{
				{Type: conditionReady, Status: metav1.ConditionFalse, Reason: "DependenciesNotReady", Message: "Pod is not ready"},
				{Type: conditionFinished, Status: metav1.ConditionTrue, Reason: reasonPodFailed, Message: "Pod failed"},
			}
		} else {
			conditions = []metav1.Condition{
				{Type: conditionReady, Status: metav1.ConditionTrue, Reason: "DependenciesReady"},
				{Type: conditionSuspended, Status: metav1.ConditionFalse, Reason: "NotSuspended"},
			}
		}
	}
	encoded := make([]any, 0, len(conditions))
	for _, c := range conditions {
		c.ObservedGeneration = gen
		c.LastTransitionTime = metav1.Now()
		object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&c)
		if err != nil {
			panic(err)
		}
		encoded = append(encoded, object)
	}
	_ = unstructured.SetNestedSlice(sandbox.Object, encoded, "status", "conditions")
}

// Exec runs command as the conformance image and the file helper do.
func (f *fakeCluster) Exec(_ context.Context, pod string, command []string, stdin []byte) (v1alpha1.ExecResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.pods[pod]
	if p == nil {
		return v1alpha1.ExecResult{}, fmt.Errorf("pods %q not found", pod)
	}
	files := func(path string) map[string][]byte {
		if path == v1alpha1.DataPath || strings.HasPrefix(path, v1alpha1.DataPath+"/") {
			return f.claims[p.claim]
		}
		return p.root
	}
	switch {
	case len(command) == 1 && command[0] == "true":
		return v1alpha1.ExecResult{}, nil
	case len(command) == 1 && command[0] == "false":
		return v1alpha1.ExecResult{ExitCode: 1}, nil
	case len(command) == 1 && command[0] == "cat":
		return v1alpha1.ExecResult{Stdout: stdin}, nil
	case len(command) == 2 && command[0] == "cat":
		content, ok := files(command[1])[command[1]]
		if !ok {
			return v1alpha1.ExecResult{ExitCode: 1, Stderr: []byte("cat: no such file")}, nil
		}
		return v1alpha1.ExecResult{Stdout: content}, nil
	case len(command) >= 3 && command[0] == podguest.HelperPath && command[1] == "read":
		content, ok := files(command[2])[command[2]]
		if !ok {
			return v1alpha1.ExecResult{ExitCode: podguest.ExitFileNotFound}, nil
		}
		if len(command) == 4 {
			limit, err := strconv.ParseInt(command[3], 10, 64)
			if err != nil {
				return v1alpha1.ExecResult{}, err
			}
			if int64(len(content)) > limit {
				return v1alpha1.ExecResult{ExitCode: podguest.ExitTooLarge}, nil
			}
		}
		return v1alpha1.ExecResult{Stdout: content}, nil
	case len(command) == 3 && command[0] == podguest.HelperPath && command[1] == "write":
		files(command[2])[command[2]] = append([]byte(nil), stdin...)
		return v1alpha1.ExecResult{}, nil
	}

	return v1alpha1.ExecResult{ExitCode: 127, Stderr: []byte(command[0] + ": not found")}, nil
}

// Dial connects to the conformance image's echo.
func (f *fakeCluster) Dial(_ context.Context, pod string, _ uint16) (net.Conn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pods[pod] == nil {
		return nil, errors.New("pod not found")
	}
	client, server := net.Pipe()
	go func() {
		_, _ = io.Copy(server, server)
		_ = server.Close()
	}()

	return client, nil
}

// sandbox returns the Sandbox name as the API server holds it.
func (f *fakeCluster) sandbox(t *testing.T, name string) *unstructured.Unstructured {
	t.Helper()
	obj, err := f.dynamic.Tracker().Get(sandboxes, testNamespace, name)
	if err != nil {
		t.Fatalf("get sandbox %s: %v", name, err)
	}

	return obj.(*unstructured.Unstructured)
}
