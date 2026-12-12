package podworkspace

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/yaml"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// providerRole is the Role the conformance suite runs the provider under (testdata/rbac.yaml), the
// one the chart's Role is held equal to.
func providerRole(t *testing.T) rbacv1.Role {
	t.Helper()
	data, err := os.ReadFile("testdata/rbac.yaml")
	require.NoError(t, err)
	for _, doc := range strings.Split(string(data), "\n---\n") {
		var role rbacv1.Role
		if err := yaml.Unmarshal([]byte(doc), &role); err == nil && role.Kind == "Role" {
			return role
		}
	}
	require.FailNow(t, "testdata/rbac.yaml holds no Role")

	return rbacv1.Role{}
}

func allows(role rbacv1.Role, action k8stesting.Action) bool {
	gvr := action.GetResource()
	resource := gvr.Resource
	if action.GetSubresource() != "" {
		resource += "/" + action.GetSubresource()
	}
	for _, rule := range role.Rules {
		if (contains(rule.APIGroups, gvr.Group)) && contains(rule.Resources, resource) && contains(rule.Verbs, action.GetVerb()) {
			return true
		}
	}

	return false
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want || item == "*" {
			return true
		}
	}

	return false
}

func TestAdoptionStaysInsideTheProvidersRole(t *testing.T) {
	f := newFixture(t, false, false)
	legacyWorkspace(t, f, "old")
	f.kube.ClearActions()

	_, _, err := f.provider.Create(t.Context(), "old", testSpec())
	require.NoError(t, err)
	_, err = f.provider.List(t.Context())
	require.NoError(t, err)

	role := providerRole(t)
	var patched, updated bool
	for _, action := range f.kube.Actions() {
		if !slices.Contains([]string{"pods", "persistentvolumeclaims", "networkpolicies"}, action.GetResource().Resource) {
			continue // discovery, which every authenticated account may read
		}
		assert.True(t, allows(role, action), "the Role denies %s %s", action.GetVerb(), action.GetResource().Resource)
		patched = patched || (action.GetVerb() == "patch" && action.GetResource().Resource == "pods")
		updated = updated || (action.GetVerb() == "update" && action.GetResource().Resource == "networkpolicies")
	}
	assert.True(t, patched && updated, "the test saw the adoption patch a Pod and update a policy")
}

func TestAdoptionLeavesAForeignPodAndPolicyAlone(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	legacyWorkspace(t, f, "old")
	pods := f.kube.CoreV1().Pods(testNamespace)
	pod, err := pods.Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	pod.Labels = map[string]string{legacyLabelWorkspace: "someone-else"}
	_, err = pods.Update(ctx, pod, metav1.UpdateOptions{})
	require.NoError(t, err)
	policies := f.kube.NetworkingV1().NetworkPolicies(testNamespace)
	policy, err := policies.Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	policy.Spec.PodSelector.MatchLabels = map[string]string{"app": "other"}
	_, err = policies.Update(ctx, policy, metav1.UpdateOptions{})
	require.NoError(t, err)

	_, _, err = f.provider.Create(ctx, "old", testSpec())
	require.NoError(t, err)

	pod, err = pods.Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{legacyLabelWorkspace: "someone-else"}, pod.Labels)
	policy, err = policies.Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"app": "other"}, policy.Spec.PodSelector.MatchLabels)
}

func TestAdoptionRetriesAConflictOnThePolicy(t *testing.T) {
	f := newFixture(t, false, false)
	legacyWorkspace(t, f, "old")
	conflicts := 2
	f.kube.PrependReactor("update", "networkpolicies", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts > 0 {
			conflicts--

			return true, nil, apierrors.NewConflict(schema.GroupResource{Resource: "networkpolicies"}, "old", errors.New("changed"))
		}

		return false, nil, nil
	})

	_, _, err := f.provider.Create(t.Context(), "old", testSpec())
	require.NoError(t, err)
	policy, err := f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(t.Context(), "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, workspaceLabels("old"), policy.Spec.PodSelector.MatchLabels)
}

func TestAdoptionFailingPartwayIsFinishedByTheNextCall(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	legacyWorkspace(t, f, "old")
	fail := true
	f.kube.PrependReactor("patch", "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
		if fail {
			return true, nil, errors.New("api server went away")
		}

		return false, nil, nil
	})

	_, _, err := f.provider.Create(ctx, "old", testSpec())
	require.Error(t, err)
	claim, err := f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{legacyLabelWorkspace: "old"}, claim.Labels, "the claim is the commit point and stays old")

	fail = false
	_, _, err = f.provider.Create(ctx, "old", testSpec())
	require.NoError(t, err)
	claim, err = f.kube.CoreV1().PersistentVolumeClaims(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{labelWorkspace: "old"}, claim.Labels)
}

func TestACallFinishesAPodAndPolicyLeftOnTheOldKeysByAMigratedClaim(t *testing.T) {
	f := newFixture(t, false, false)
	ctx := t.Context()
	legacyWorkspace(t, f, "old")
	claims := f.kube.CoreV1().PersistentVolumeClaims(testNamespace)
	claim, err := claims.Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	claim.Labels = map[string]string{labelWorkspace: "old"}
	claim.Annotations = map[string]string{annotationSpec: claim.Annotations[legacyAnnotationSpec], annotationDesired: desiredRunning}
	_, err = claims.Update(ctx, claim, metav1.UpdateOptions{})
	require.NoError(t, err)

	_, _, err = f.provider.Create(ctx, "old", testSpec())
	require.NoError(t, err)

	pod, err := f.kube.CoreV1().Pods(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{labelWorkspace: "old"}, pod.Labels)
	policy, err := f.kube.NetworkingV1().NetworkPolicies(testNamespace).Get(ctx, "old", metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, workspaceLabels("old"), policy.Spec.PodSelector.MatchLabels)
}

func TestListSkipsAWorkspaceItCannotAdopt(t *testing.T) {
	f := newFixture(t, false, false)
	legacyWorkspace(t, f, "bad")
	legacyWorkspace(t, f, "fine")
	f.kube.PrependReactor("patch", "persistentvolumeclaims", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if patch, ok := action.(k8stesting.PatchAction); ok && patch.GetName() == "bad" {
			return true, nil, errors.New("forbidden")
		}

		return false, nil, nil
	})

	list, err := f.provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, v1alpha1.Name("fine"), list[0].Name)
}
