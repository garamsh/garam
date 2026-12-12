package podworkspace

import (
	"context"
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const (
	// legacyLabelWorkspace, legacyAnnotationSpec and legacyAnnotationDesired are the keys the
	// provider wrote before #2600 moved them to bot.garam.sh/*. A workspace made then still carries
	// them until adopt moves it.
	legacyLabelWorkspace    = "garam-bot.garam.sh/workspace"
	legacyAnnotationSpec    = "garam-bot.garam.sh/spec"
	legacyAnnotationDesired = "garam-bot.garam.sh/desired"
)

// isLegacy reports whether claim is a workspace this provider made under the old keys: its old
// label holds its own name and the current label is absent. A claim whose old label holds another
// name, or none, is not the provider's.
func isLegacy(name v1alpha1.Name, claim *corev1.PersistentVolumeClaim) bool {
	return claim.Labels[labelWorkspace] == "" && claim.Labels[legacyLabelWorkspace] == string(name)
}

// adopt moves a workspace made under the old keys to the current ones, and returns its claim as
// it then is; any other claim comes back as it was. It acts only on a claim isLegacy accepts, so a
// workspace of another creator is never relabelled.
//
// The claim is the commit point and its patch is one request: the Pod and the policy are moved
// first, each only when it carries the old key with this workspace's name, and a run that fails
// midway leaves the claim old, so the next call repeats the steps, each of which is idempotent.
// Moving the Pod adds the new label and drops the old in one patch, so it is never outside its
// policy: the policy selects the new key only after the Pod holds it.
func (p *Provider) adopt(ctx context.Context, name v1alpha1.Name, claim *corev1.PersistentVolumeClaim) (*corev1.PersistentVolumeClaim, error) {
	if !isLegacy(name, claim) {
		return claim, nil
	}
	held, err := specOf(&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{
		annotationSpec: claim.Annotations[legacyAnnotationSpec],
	}}})
	if err != nil {
		return nil, err
	}
	if err := p.movePod(ctx, name); err != nil {
		return nil, err
	}
	if err := p.movePolicy(ctx, name, held); err != nil {
		return nil, err
	}

	annotations := map[string]any{annotationSpec: claim.Annotations[legacyAnnotationSpec], legacyAnnotationSpec: nil, legacyAnnotationDesired: nil}
	if desired := claim.Annotations[legacyAnnotationDesired]; desired != "" {
		annotations[annotationDesired] = desired
	}
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"labels":      map[string]any{labelWorkspace: string(name), legacyLabelWorkspace: nil},
		"annotations": annotations,
	}})
	if err != nil {
		return nil, fmt.Errorf("encode patch: %w", err)
	}
	adopted, err := p.kube.CoreV1().PersistentVolumeClaims(p.cfg.Namespace).Patch(ctx, string(name), types.MergePatchType, patch, metav1.PatchOptions{})
	if err != nil {
		return nil, fmt.Errorf("adopt claim %s: %w", name, err)
	}

	return adopted, nil
}

// settle finishes the move of a workspace whose claim is already on the current keys, for the
// Pod or policy a run that was cut short left on the old ones. Each is touched only when it
// carries the old key with this workspace's name.
func (p *Provider) settle(ctx context.Context, name v1alpha1.Name, claim *corev1.PersistentVolumeClaim) error {
	if claim.Labels[labelWorkspace] != string(name) {
		return nil
	}
	spec, err := specOf(claim)
	if err != nil {
		return err
	}
	if err := p.movePod(ctx, name); err != nil {
		return err
	}

	return p.movePolicy(ctx, name, spec)
}

// movePod puts the workspace's Pod on the current label when it carries the old one with the
// workspace's name; a Pod that is absent or carries anything else is left as it is.
func (p *Provider) movePod(ctx context.Context, name v1alpha1.Name) error {
	pods := p.kube.CoreV1().Pods(p.cfg.Namespace)
	pod, err := pods.Get(ctx, string(name), metav1.GetOptions{})
	if isNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get pod %s: %w", name, err)
	}
	if pod.Labels[legacyLabelWorkspace] != string(name) {
		return nil
	}
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"labels": map[string]any{labelWorkspace: string(name), legacyLabelWorkspace: nil},
	}})
	if err != nil {
		return fmt.Errorf("encode patch: %w", err)
	}
	if _, err := pods.Patch(ctx, string(name), types.MergePatchType, patch, metav1.PatchOptions{}); err != nil && !isNotFound(err) {
		return fmt.Errorf("adopt pod %s: %w", name, err)
	}

	return nil
}

// movePolicy points the workspace's network policy at the current label when it selects the old
// one with the workspace's name, retrying a conflict with a concurrent writer; a policy that is
// absent or selects anything else is left as it is.
func (p *Provider) movePolicy(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec) error {
	policies := p.kube.NetworkingV1().NetworkPolicies(p.cfg.Namespace)
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		old, err := policies.Get(ctx, string(name), metav1.GetOptions{})
		if err != nil {
			return err
		}
		if old.Spec.PodSelector.MatchLabels[legacyLabelWorkspace] != string(name) {
			return nil
		}
		policy := policyFor(name, spec, p.cfg.Namespace)
		policy.ResourceVersion, policy.Labels, policy.Annotations = old.ResourceVersion, old.Labels, old.Annotations
		_, err = policies.Update(ctx, policy, metav1.UpdateOptions{})

		return err
	})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("adopt network policy %s: %w", name, err)
	}

	return nil
}

// workspaceOfLabels is the workspace name a snapshot or object labels name, under the current key
// or the old one.
func workspaceOfLabels(labels map[string]string) string {
	if v := labels[labelWorkspace]; v != "" {
		return v
	}

	return labels[legacyLabelWorkspace]
}
