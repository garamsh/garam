//go:build chart

package chart

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
	"github.com/garamsh/garam/bot/pkg/podguest"

	"github.com/garamsh/garam/bot/operator/internal/bodyplace"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// installedComputers are the computers of a place whose commands before a body is made find nothing to do.
type installedComputers struct{ *workspacefake.Provider }

func (c installedComputers) Ended(context.Context, v1alpha1.Name) (bool, error) { return true, nil }

func (c installedComputers) Exec(
	ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest,
) (v1alpha1.ExecResult, error) {
	if len(req.Command) > 0 && (req.Command[0] == "sh" || req.Command[0] == podguest.HelperPath) {
		return v1alpha1.ExecResult{}, nil
	}

	return c.Provider.Exec(ctx, name, req)
}

// oneBody answers every workspace the same body.
type oneBody struct{ body bodyworkspace.Body }

func (b oneBody) Body(context.Context, v1alpha1.Name) (bodyworkspace.Body, error) { return b.body, nil }

func (b oneBody) Leaving(context.Context, v1alpha1.Name) (bool, error) { return false, nil }

// connectorArgs are the connector's flags as the chart renders them, by name.
func connectorArgs(t *testing.T, objects []runtime.Object) map[string]string {
	t.Helper()
	args := map[string]string{}
	for _, object := range objects {
		deployment, ok := object.(*appsv1.Deployment)
		if !ok || deployment.Name != releaseName+"-connector" {
			continue
		}
		for _, arg := range deployment.Spec.Template.Spec.Containers[0].Args {
			name, value, _ := strings.Cut(arg, "=")
			args[name] = value
		}
	}
	require.NotEmpty(t, args["--bodies-namespace"])

	return args
}

// TestChart_TheConnectorMakesNoBodyWithoutThePolicyItRenders installs into an API server what the chart
// renders for bodies, and runs the place as the connector's ServiceAccount, with the rights the chart's
// Roles give it and nothing more.
func TestChart_TheConnectorMakesNoBodyWithoutThePolicyItRenders(t *testing.T) {
	environment := &envtest.Environment{CRDDirectoryPaths: []string{"../bodyworkspace/testdata"},
		ErrorIfCRDPathMissing: true}
	config, err := environment.Start()
	require.NoError(t, err)
	t.Cleanup(func() { _ = environment.Stop() })
	admin, err := client.New(config, client.Options{})
	require.NoError(t, err)

	for _, name := range []string{releaseNamespace, bodiesNamespace, sandboxNamespace} {
		require.NoError(t, admin.Create(t.Context(), &corev1.Namespace{
			Name: name, Labels: map[string]string{"pod-security.kubernetes.io/enforce": podSecurityRestricted}}))
	}
	var typed []runtime.Object
	var policy, binding client.Object
	for _, object := range render(t, bodiesValues...) {
		kind := object.GetKind()
		switch {
		case kind == "Deployment":
			deployment := &appsv1.Deployment{}
			require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, deployment))
			typed = append(typed, deployment)
		case kind == policyKind:
			policy = object.DeepCopy()
		case kind == policyKind+"Binding":
			binding = object.DeepCopy()
		case (kind == "Role" || kind == "RoleBinding") &&
			(object.GetNamespace() == bodiesNamespace || object.GetNamespace() == sandboxNamespace):
			require.NoError(t, admin.Create(t.Context(), object.DeepCopy()))
		}
	}
	require.NotNil(t, policy)
	require.NotNil(t, binding)
	install := func(object client.Object) {
		fresh := object.DeepCopyObject().(client.Object)
		require.NoError(t, admin.Create(t.Context(), fresh))
	}
	install(policy)
	install(binding)

	args := connectorArgs(t, typed)
	routes, err := bodyplace.ParseRoutes(args["--bodies-routes"])
	require.NoError(t, err)
	hash := args["--bodies-policy-hash"]

	user := "system:serviceaccount:" + releaseNamespace + ":" + releaseName + "-connector"
	asConnector := rest.CopyConfig(config)
	asConnector.Impersonate = rest.ImpersonationConfig{UserName: user}
	connector, err := kubernetes.NewForConfig(asConnector)
	require.NoError(t, err)

	provider, err := bodyworkspace.New(bodyworkspace.Config{
		Rest: asConnector, Computers: installedComputers{workspacefake.New(v1alpha1.Capabilities{BoundedRead: true})},
		Bodies: oneBody{bodyworkspace.Body{
			Route: "first.provider",
			Models: []bodyworkspace.Model{{Provider: "anthropic", Name: "model-a", WindowTokens: 200000,
				MaxAnswerTokens: 8000}},
			Computer: bodyworkspace.Computer{URL: "https://node.example:9443", Namespace: sandboxNamespace},
		}},
		Namespace: args["--bodies-namespace"], ComputerNamespace: sandboxNamespace,
		AdamImage: args["--bodies-adam-image"], AdapterImage: args["--bodies-adapter-image"],
		Routes: routes.Places(), Policy: policy.GetName(), PolicyHash: hash,
	})
	require.NoError(t, err)

	prefix := workspaceaccess.Release{Namespace: releaseNamespace, Name: releaseName}.Prefix()
	name := func(digit string) v1alpha1.Name { return v1alpha1.Name(prefix + strings.Repeat(digit, 40)) }
	// answers waits until the API server answers a Pod the policy refuses as holds says, so that a change
	// of the policy has taken hold.
	var last error
	answers := func(holds func(error) bool) {
		require.Eventually(t, func() bool {
			_, err := connector.CoreV1().Pods(bodiesNamespace).Create(t.Context(), &corev1.Pod{
				// A Pod of a body's name and another ServiceAccount, which the policy alone refuses.
				Name: string(name("9")),
				Spec: corev1.PodSpec{
					SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr.To(true),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					Containers: []corev1.Container{{Name: "c", Image: "x",
						SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr.To(false),
							Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}},
				},
			}, metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}})
			last = err
			return holds(err)
		}, 30*time.Second, 100*time.Millisecond, "last answer %v", &last)
	}
	inForce := func() {
		answers(func(err error) bool { return err != nil && strings.Contains(err.Error(), "(policy "+hash+")") })
	}
	gone := func() { answers(func(err error) bool { return err == nil }) }

	spec := v1alpha1.Spec{Image: adamImage, Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20,
		DiskBytes: 1 << 30}}
	pods := connector.CoreV1().Pods(bodiesNamespace)
	refused := func(workspace v1alpha1.Name) {
		ws, _, err := provider.Create(t.Context(), workspace, spec)
		require.NoError(t, err)
		assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
		assert.Contains(t, ws.Status.Reason, "the bodies' admission policy was not found")
		_, err = pods.Get(t.Context(), string(workspace), metav1.GetOptions{})
		assert.True(t, apierrors.IsNotFound(err), "no Pod is made: %v", err)
	}
	remove := func(object client.Object) {
		require.NoError(t, admin.Delete(t.Context(), object.DeepCopyObject().(client.Object)))
	}

	inForce()
	remove(policy)
	gone()
	refused(name("1"))
	install(policy)
	inForce()

	remove(binding)
	gone()
	refused(name("2"))
	install(binding)
	inForce()

	held := &admissionv1.ValidatingAdmissionPolicy{}
	key := client.ObjectKey{Name: policy.GetName()}
	require.NoError(t, admin.Get(t.Context(), key, held))
	other := strings.Repeat("b", len(hash))
	changed := held.DeepCopy()
	for i := range changed.Spec.Validations {
		changed.Spec.Validations[i].Message = strings.ReplaceAll(changed.Spec.Validations[i].Message, hash, other)
	}
	require.NoError(t, admin.Update(t.Context(), changed))
	answers(func(err error) bool { return err != nil && strings.Contains(err.Error(), other) })
	refused(name("3"))
	remove(policy)
	install(policy)
	inForce()

	// The control, and the policy taken away while a body is there.
	_, _, err = provider.Create(t.Context(), name("4"), spec)
	require.NoError(t, err)
	made, err := pods.Get(t.Context(), string(name("4")), metav1.GetOptions{})
	require.NoError(t, err, "under the policy the chart renders, the chart's rights make a body")
	remove(policy)
	gone()
	_, _, err = provider.Create(t.Context(), name("4"), spec)
	require.NoError(t, err)
	left, err := pods.Get(t.Context(), string(name("4")), metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, made.UID, left.UID, "the body that is there is left")
	refused(name("5"))
}
