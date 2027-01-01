// Package bodyworkspace_test holds the admission policy of bot ADR 0153 to an API server: what it lets
// the connector make, and what it refuses.
package bodyworkspace_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const (
	adamImage    = "registry.example/adam@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	adapterImage = "registry.example/adapter@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	prefix       = "w0123456789ab-"
	audience     = "sandbox-node-api"
	firstRoute   = "first"
	firstKey     = "key-first"
	secondKey    = "key-second"
	sandboxGroup = "agents.x-k8s.io"
	verbGet      = "get"
	verbCreate   = "create"
	verbDelete   = "delete"
	// takesHold bounds how long the API server takes to act on a policy or a right that was written.
	takesHold = 30 * time.Second
)

// workspace is the name of a workspace of the release.
var workspace = v1alpha1.Name(prefix + strings.Repeat("1", 40))

var egressPolicies = schema.GroupVersionResource{Group: "sandbox.garam.sh", Version: "v1alpha1",
	Resource: "egresspolicies"}

// server is envtest's API server, as its administrator.
var server *rest.Config

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	env := &envtest.Environment{CRDDirectoryPaths: []string{"testdata"}, ErrorIfCRDPathMissing: true}
	entries, _ := os.ReadDir(filepath.Join("..", "..", "bin", "k8s"))
	// The newest fetched, where the caller names none.
	if os.Getenv("KUBEBUILDER_ASSETS") == "" && len(entries) > 0 {
		env.BinaryAssetsDirectory = filepath.Join("..", "..", "bin", "k8s", entries[len(entries)-1].Name())
	}
	cfg, err := env.Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, "start envtest:", err)
		return 1
	}
	defer func() { _ = env.Stop() }()
	cfg.QPS, cfg.Burst = 200, 400
	server = cfg

	return m.Run()
}

// place is a release with bodies on: its two namespaces, the connector with its rights, the policy in
// force, and a provider that runs as the connector.
type place struct {
	*bodyworkspace.Provider
	bodies, sandboxes, policy, hash, connectorName string
	// log is what the provider logged, which it writes within a test's own calls.
	log bytes.Buffer
	// admin is the cluster's administrator, and connector the connector.
	admin, connector               kubernetes.Interface
	adminDynamic, connectorDynamic dynamic.Interface
}

var places atomic.Int32

func newPlace(t *testing.T) *place {
	t.Helper()
	n := places.Add(1)
	p := &place{
		bodies: fmt.Sprintf("bodies-%d", n), sandboxes: fmt.Sprintf("sandboxes-%d", n),
		policy: fmt.Sprintf("release-%d-bodies", n),
	}
	p.connectorName = fmt.Sprintf("system:serviceaccount:release-%d:connector", n)
	user := p.connectorName
	asConnector := rest.CopyConfig(server)
	asConnector.Impersonate = rest.ImpersonationConfig{UserName: user}
	var err error
	p.admin, err = kubernetes.NewForConfig(server)
	require.NoError(t, err)
	p.connector, err = kubernetes.NewForConfig(asConnector)
	require.NoError(t, err)
	p.adminDynamic, err = dynamic.NewForConfig(server)
	require.NoError(t, err)
	p.connectorDynamic, err = dynamic.NewForConfig(asConnector)
	require.NoError(t, err)

	for _, name := range []string{p.bodies, p.sandboxes} {
		_, err := p.admin.CoreV1().Namespaces().Create(t.Context(), &corev1.Namespace{
			Name: name, Labels: map[string]string{"pod-security.kubernetes.io/enforce": "restricted"}}, metav1.CreateOptions{})
		require.NoError(t, err)
	}
	// The connector's rights as decision 6 lists them, with the reads they need.
	p.grant(t, p.bodies, user,
		rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods"},
			Verbs: []string{verbGet, "list", verbCreate, verbDelete}},
		rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods/exec", "serviceaccounts/token"},
			Verbs: []string{verbCreate}},
		rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"persistentvolumeclaims"},
			Verbs: []string{verbGet, verbCreate, verbDelete}},
		rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"serviceaccounts"},
			Verbs: []string{verbCreate, verbDelete}},
		rbacv1.PolicyRule{APIGroups: []string{"sandbox.garam.sh"}, Resources: []string{"egresspolicies"},
			Verbs: []string{verbGet, "list", verbCreate, "update", verbDelete}})
	p.grant(t, p.sandboxes, user,
		rbacv1.PolicyRule{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"roles", "rolebindings"},
			Verbs: []string{verbGet, verbCreate, verbDelete}},
		// What a body is given the connector has to hold, as it does today to reach the node API.
		rbacv1.PolicyRule{APIGroups: []string{sandboxGroup}, Resources: []string{"sandboxes/exec"},
			Verbs: []string{verbCreate}},
		rbacv1.PolicyRule{APIGroups: []string{sandboxGroup}, Resources: []string{"sandboxes/files"},
			Verbs: []string{verbGet, "update"}})

	routes := map[string]bodyworkspace.Route{
		firstRoute: {Secret: firstKey, EgressPolicy: "model-first", Host: "first.example:443"},
		"second":   {Secret: secondKey, EgressPolicy: "model-second", Host: "second.example:443"},
	}
	text, hash, err := bodyworkspace.RenderPolicy(bodyworkspace.PolicySettings{
		Name: p.policy, Connector: user, Bodies: p.bodies, Sandboxes: p.sandboxes, Prefix: prefix, Audience: audience,
		AdamImage: adamImage, AdapterImage: adapterImage, Routes: routes,
	})
	require.NoError(t, err)
	p.hash = hash
	p.Provider, err = bodyworkspace.New(bodyworkspace.Config{
		Rest: asConnector, Computers: newComputers(), Bodies: p, Namespace: p.bodies, ComputerNamespace: p.sandboxes,
		AdamImage: adamImage, AdapterImage: adapterImage, Routes: routes, Policy: p.policy, PolicyHash: hash,
		Log:          slog.New(slog.NewJSONHandler(&p.log, nil)),
		NodeSelector: map[string]string{"example/gateway": "true"},
	})
	require.NoError(t, err)
	p.applyPolicy(t, text)
	p.awaitProbe(t, "the policy is in force", func(err error) bool {
		return err != nil && strings.Contains(err.Error(), hash)
	})

	return p
}

// Leaving says that no bot here leaves its body.
func (p *place) Leaving(context.Context, v1alpha1.Name) (bool, error) { return false, nil }

// Body answers a body with one tool server.
func (p *place) Body(context.Context, v1alpha1.Name) (bodyworkspace.Body, error) {
	return bodyworkspace.Body{
		Route: firstRoute,
		Models: []bodyworkspace.Model{{Provider: "anthropic", Name: "model-1", WindowTokens: 200000,
			MaxAnswerTokens: 8000}},
		Computer: bodyworkspace.Computer{URL: "https://node.example:9443", Namespace: p.sandboxes},
		Tools:    []bodyworkspace.Tool{{Name: "hub", URL: "https://tools.example/tools/hub"}},
	}, nil
}

// grant gives user rules in namespace.
func (p *place) grant(t *testing.T, namespace, user string, rules ...rbacv1.PolicyRule) {
	t.Helper()
	role, err := p.admin.RbacV1().Roles(namespace).Create(t.Context(), &rbacv1.Role{
		GenerateName: "connector-", Rules: rules}, metav1.CreateOptions{})
	require.NoError(t, err)
	_, err = p.admin.RbacV1().RoleBindings(namespace).Create(t.Context(), &rbacv1.RoleBinding{
		GenerateName: "connector-",
		RoleRef:      rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: role.Name},
		Subjects:     []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: user}},
	}, metav1.CreateOptions{})
	require.NoError(t, err)
}

// applyPolicy makes the policy and the binding of text, in place of those of their name.
func (p *place) applyPolicy(t *testing.T, text string) {
	t.Helper()
	rules, bound, found := strings.Cut(text, "\n---\n")
	require.True(t, found)
	var policy admissionv1.ValidatingAdmissionPolicy
	require.NoError(t, yaml.UnmarshalStrict([]byte(rules), &policy))
	var binding admissionv1.ValidatingAdmissionPolicyBinding
	require.NoError(t, yaml.UnmarshalStrict([]byte(bound), &binding))

	admission := p.admin.AdmissionregistrationV1()
	if held, err := admission.ValidatingAdmissionPolicies().Get(t.Context(), policy.Name,
		metav1.GetOptions{}); err == nil {
		policy.ResourceVersion = held.ResourceVersion
		_, err = admission.ValidatingAdmissionPolicies().Update(t.Context(), &policy, metav1.UpdateOptions{})
		require.NoError(t, err)
		return
	}
	_, err := admission.ValidatingAdmissionPolicies().Create(t.Context(), &policy, metav1.CreateOptions{})
	require.NoError(t, err)
	_, err = admission.ValidatingAdmissionPolicyBindings().Create(t.Context(), &binding, metav1.CreateOptions{})
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		_ = admission.ValidatingAdmissionPolicyBindings().Delete(ctx, binding.Name, metav1.DeleteOptions{})
		_ = admission.ValidatingAdmissionPolicies().Delete(ctx, policy.Name, metav1.DeleteOptions{})
	})
}

// awaitProbe waits until the connector's dry run of a small Pod of another ServiceAccount is answered as
// holds says. Such a Pod is valid at restricted, so the policy alone refuses it.
func (p *place) awaitProbe(t *testing.T, what string, holds func(error) bool) {
	t.Helper()
	var last error
	require.Eventually(t, func() bool {
		_, last = p.connector.CoreV1().Pods(p.bodies).Create(t.Context(), smallPod(string(workspace)[:53]+"9"),
			metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
		return holds(last)
	}, takesHold, 50*time.Millisecond, "%s: last answer %v", what, &last)
}

// body makes the body of workspace and answers its Pod as a request for a new one would hold it.
func (p *place) body(t *testing.T) *corev1.Pod {
	t.Helper()
	_, _, err := p.Create(t.Context(), workspace, v1alpha1.Spec{
		Image:     adamImage,
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30},
		Ports:     []uint16{7700},
	})
	require.NoError(t, err)
	pod, err := p.admin.CoreV1().Pods(p.bodies).Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	fresh := &corev1.Pod{Name: pod.Name, Labels: pod.Labels, Annotations: pod.Annotations,
		Spec: pod.Spec}

	return fresh
}

// refusedByPolicy asserts that err is the policy's refusal with message, and not that of a right, of Pod
// Security or of the API server itself.
func (p *place) refusedByPolicy(t *testing.T, err error, message string) {
	t.Helper()
	var status apierrors.APIStatus
	require.ErrorAs(t, err, &status)
	require.NotNil(t, status.Status().Details, "%v", err)
	causes := make([]string, 0, len(status.Status().Details.Causes))
	for _, cause := range status.Status().Details.Causes {
		causes = append(causes, cause.Message)
	}
	require.Equal(t, []string{fmt.Sprintf("ValidatingAdmissionPolicy '%s' with binding '%s' denied request: %s",
		p.policy, p.policy, message)},
		causes, "%v", err)
}

// refusedByRights asserts that err is a missing right's.
func refusedByRights(t *testing.T, err error) {
	t.Helper()
	require.True(t, apierrors.IsForbidden(err), "%v", err)
	require.Contains(t, err.Error(), "cannot ")
	require.NotContains(t, err.Error(), "ValidatingAdmissionPolicy")
}

// computers are interface 3's reference implementation, in which the commands that delete the tokens of
// an engine before and end what it left running find nothing to do.
type computers struct{ *workspacefake.Provider }

func newComputers() computers {
	return computers{workspacefake.New(v1alpha1.Capabilities{Stdin: true, BoundedRead: true})}
}

func (c computers) Ended(ctx context.Context, name v1alpha1.Name) (bool, error) {
	ws, err := c.Get(ctx, name)
	return err == nil && ws.Status.Phase == v1alpha1.PhaseStopped, err
}

func (c computers) Exec(
	ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest,
) (v1alpha1.ExecResult, error) {
	if len(req.Command) > 0 && (req.Command[0] == "sh" || req.Command[0] == podguest.HelperPath) {
		return v1alpha1.ExecResult{}, nil
	}

	return c.Provider.Exec(ctx, name, req)
}

// errOf is the error of a call whose answer is of no use.
func errOf[T any](_ T, err error) error { return err }
