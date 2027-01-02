package bodyworkspace_test

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const (
	bodies       = "bodies"
	sandboxes    = "sandboxes"
	adamImage    = "registry.example/adam@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	adapterImage = "registry.example/adapter@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	policyName   = "release-bodies"
	toolProxy    = "https://tools.example:8443/tools/"
)

var (
	policyHash     = strings.Repeat("a", 64)
	egressPolicies = schema.GroupVersionResource{Group: "sandbox.garam.sh", Version: "v1alpha1", Resource: "egresspolicies"}
	hostSpec       = v1alpha1.Spec{
		Image:     "registry.example/computer@sha256:2222222222222222222222222222222222222222222222222222222222222222",
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30},
		Ports:     []uint16{7700},
	}
)

// cluster is an API server under the policy, whose Pods run as soon as they are made, with the computers
// at another provider and an adapter in each body's Pod.
type cluster struct {
	*bodyworkspace.Provider
	kube    *kubefake.Clientset
	dynamic *dynamicfake.FakeDynamicClient
	// computers are interface 3's reference implementation.
	computers *computers
	adapter   *adapter
	// config is the Config the Provider was built from.
	config bodyworkspace.Config

	mu sync.Mutex
	// body is what Bodies answers.
	body bodyworkspace.Body
	// asked, where set, is told that Bodies is asked, which then waits for a word on it.
	asked chan struct{}
	// probe is the answer to a dry run of a Pod, and probes, where set, those of the dry runs to come.
	probe  error
	probes []error
	// leaving and unmet are a Bot declared on another engine, and what Bodies then cannot answer.
	leaving bool
	unmet   error
	// made counts the Pods made, and so their UIDs.
	made int
}

// newCluster returns a cluster with one provider over it.
func newCluster(t *testing.T, routes ...bodyworkspace.Route) *cluster {
	t.Helper()
	c := &cluster{
		kube:      kubefake.NewClientset(),
		computers: &computers{Provider: workspacefake.New(v1alpha1.Capabilities{Stdin: true, Labels: true, BoundedRead: true, GatewayHosts: true, SecretBindings: true})},
		adapter:   &adapter{files: map[string][]byte{}},
		probe:     refusal(policyName, policyHash),
		body: bodyworkspace.Body{
			Route:    "anthropic",
			Models:   []bodyworkspace.Model{{Provider: "anthropic", Name: "model-1", WindowTokens: 200000, MaxAnswerTokens: 8000}},
			Computer: bodyworkspace.Computer{URL: "https://node.example:9443", Namespace: sandboxes},
			Tools:    []bodyworkspace.Tool{{Name: "hub", URL: toolProxy + "hub"}, {Name: "docs", URL: toolProxy + "docs"}},
		},
	}
	c.dynamic = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{egressPolicies: "EgressPolicyList"})
	c.kube.PrependReactor("create", "pods", c.createPod)
	route := bodyworkspace.Route{Secret: "anthropic-key-1", EgressPolicy: "model-anthropic", Host: "api.anthropic.com:443"}
	if len(routes) > 0 {
		route = routes[0]
	}
	config := clusterConfig(route)
	config.Computers, config.Bodies = c.computers, c
	c.config = config
	c.configure(t, func(*bodyworkspace.Config) {})

	return c
}

// configure changes the Config and starts the Provider again over the same cluster.
func (c *cluster) configure(t *testing.T, change func(*bodyworkspace.Config)) {
	t.Helper()
	change(&c.config)
	p, err := bodyworkspace.NewWith(c.config, c.kube, c.dynamic, c.adapter)
	require.NoError(t, err)
	c.Provider = p
}

// clusterConfig is a Config of one model route, anthropic.
func clusterConfig(route bodyworkspace.Route) bodyworkspace.Config {
	return bodyworkspace.Config{
		Computers: &computers{}, Bodies: &cluster{}, Namespace: bodies, ComputerNamespace: sandboxes,
		AdamImage: adamImage, AdapterImage: adapterImage, Policy: policyName, PolicyHash: policyHash,
		Routes: map[string]bodyworkspace.Route{"anthropic": route},
	}
}

// refusal is how the API server refuses a Pod under the policy of name whose text has hash.
func refusal(name, hash string) error {
	message := fmt.Sprintf("ValidatingAdmissionPolicy '%s' with binding '%s' denied request: "+
		"a body's Pod runs as the ServiceAccount of its own name (policy %s)", name, name, hash)

	return &apierrors.StatusError{ErrStatus: metav1.Status{
		Status: metav1.StatusFailure, Code: http.StatusUnprocessableEntity, Reason: metav1.StatusReasonInvalid,
		Message: `pods "probe" is forbidden: ` + message,
		Details: &metav1.StatusDetails{Causes: []metav1.StatusCause{{Message: message}}},
	}}
}

// Body answers the one body of the test.
func (c *cluster) Body(context.Context, v1alpha1.Name) (bodyworkspace.Body, error) {
	if c.asked != nil {
		c.asked <- struct{}{}
		<-c.asked
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.body, c.unmet
}

// Leaving answers whether the Bot is declared on another engine.
func (c *cluster) Leaving(context.Context, v1alpha1.Name) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.leaving, nil
}

func (c *cluster) createPod(action k8stesting.Action) (bool, runtime.Object, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	create := action.(k8stesting.CreateActionImpl)
	pod := create.GetObject().(*corev1.Pod)
	if len(create.GetCreateOptions().DryRun) > 0 {
		if len(c.probes) > 0 {
			next := c.probes[0]
			c.probes = c.probes[1:]

			return true, pod, next
		}

		return true, pod, c.probe
	}
	c.made++
	pod.UID = types.UID(fmt.Sprint(c.made))
	pod.Status = corev1.PodStatus{Phase: corev1.PodRunning, Conditions: []corev1.PodCondition{
		{Type: corev1.PodReady, Status: corev1.ConditionTrue}}}

	return false, nil, nil // to the tracker, which keeps it
}

// pod is the body's Pod, nil where there is none.
func (c *cluster) deletePod(t *testing.T, name v1alpha1.Name) {
	t.Helper()
	require.NoError(t, c.kube.CoreV1().Pods(bodies).Delete(t.Context(), string(name), metav1.DeleteOptions{}))
}

func (c *cluster) pod(t *testing.T, name v1alpha1.Name) *corev1.Pod {
	t.Helper()
	pod, err := c.kube.CoreV1().Pods(bodies).Get(t.Context(), string(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	require.NoError(t, err)

	return pod
}

// policies are the hosts of each EgressPolicy in the bodies' namespace, by name.
func (c *cluster) policies(t *testing.T) map[string]string {
	t.Helper()
	list, err := c.dynamic.Resource(egressPolicies).Namespace(bodies).List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	out := map[string]string{}
	for _, policy := range list.Items {
		out[policy.GetName()] = fmt.Sprint(policy.Object["spec"])
	}

	return out
}

// computers hold token files of an engine before, which a command of a body's provider deletes.
type computers struct {
	*workspacefake.Provider
	// tokens are the files, and keep has the command fail.
	tokens map[string]bool
	keep   bool
	// dials counts the connections made to a computer.
	dials int
	// lingers is whether a stopped computer's Pod is still there.
	lingers bool
	// old has the computer's helper be one with no command to end processes, and ends counts the calls of it.
	old  bool
	ends int
}

func (c *computers) Ended(ctx context.Context, name v1alpha1.Name) (bool, error) {
	ws, err := c.Get(ctx, name)
	return err == nil && ws.Status.Phase == v1alpha1.PhaseStopped && !c.lingers, err
}

func (c *computers) Exec(ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	if slices.Equal(req.Command, []string{podguest.HelperPath, "end"}) {
		c.ends++
		if c.old {
			return v1alpha1.ExecResult{ExitCode: 1, Stderr: []byte("usage: workspacefile read <path>\n")}, nil
		}

		return v1alpha1.ExecResult{}, nil
	}
	if len(req.Command) != 5 || req.Command[0] != "sh" || !strings.Contains(req.Command[2], "-delete") {
		return c.Provider.Exec(ctx, name, req)
	}
	if c.keep {
		return v1alpha1.ExecResult{ExitCode: 1, Stderr: []byte("read-only file system")}, nil
	}
	maps.DeleteFunc(c.tokens, func(path string, _ bool) bool { return strings.HasPrefix(path, req.Command[4]+"/") })

	return v1alpha1.ExecResult{}, nil
}

func (c *computers) Dial(ctx context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	c.dials++
	return c.Provider.Dial(ctx, name, port)
}

// adapter is the container of that name: the file helper over files, and an echo at every port.
type adapter struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (a *adapter) Exec(_ context.Context, _ string, command []string, stdin []byte) (v1alpha1.ExecResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if command[0] != podguest.HelperPath || !strings.HasPrefix(command[2], access.TokenDir) {
		return v1alpha1.ExecResult{ExitCode: 127}, nil
	}
	if command[1] == "write" {
		a.files[command[2]] = stdin
		return v1alpha1.ExecResult{}, nil
	}
	content, ok := a.files[command[2]]
	if !ok {
		return v1alpha1.ExecResult{ExitCode: podguest.ExitFileNotFound}, nil
	}

	return v1alpha1.ExecResult{Stdout: content}, nil
}

func (a *adapter) Dial(context.Context, string, uint16) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		_, _ = io.Copy(server, server)
		_ = server.Close()
	}()

	return client, nil
}
