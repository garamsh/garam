package podworkspace

import (
	"context"
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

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
// The claim is the commit point: its patch comes after the Pod carries the new label and the
// policy selects it, so a run that fails midway leaves the claim old and the next call repeats the
// steps, each of which is idempotent. The old label leaves the Pod last, so no step leaves the
// Pod outside its policy.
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
	if err := p.patchPod(ctx, name, map[string]any{labelWorkspace: string(name)}); err != nil {
		return nil, err
	}
	policies := p.kube.NetworkingV1().NetworkPolicies(p.cfg.Namespace)
	old, err := policies.Get(ctx, string(name), metav1.GetOptions{})
	switch {
	case err == nil:
		policy := policyFor(name, held, p.cfg.Namespace)
		policy.ResourceVersion, policy.Labels, policy.Annotations = old.ResourceVersion, old.Labels, old.Annotations
		if _, err := policies.Update(ctx, policy, metav1.UpdateOptions{}); err != nil {
			return nil, fmt.Errorf("update network policy %s: %w", name, err)
		}
	case !isNotFound(err):
		return nil, fmt.Errorf("get network policy %s: %w", name, err)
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
	if err := p.patchPod(ctx, name, map[string]any{legacyLabelWorkspace: nil}); err != nil {
		return nil, err
	}

	return adopted, nil
}

// patchPod merges labels into the workspace's Pod; a Pod that is not there is nothing to patch.
func (p *Provider) patchPod(ctx context.Context, name v1alpha1.Name, labels map[string]any) error {
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"labels": labels}})
	if err != nil {
		return fmt.Errorf("encode patch: %w", err)
	}
	_, err = p.kube.CoreV1().Pods(p.cfg.Namespace).Patch(ctx, string(name), types.MergePatchType, patch, metav1.PatchOptions{})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("adopt pod %s: %w", name, err)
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
