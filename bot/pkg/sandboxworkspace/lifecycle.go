package sandboxworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/utils/ptr"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

func (p *Provider) resource() dynamic.ResourceInterface {
	return p.dynamic.Resource(sandboxes).Namespace(p.cfg.Namespace)
}

// Create makes the workspace's Sandbox, running (LIFE-1, LIFE-2). A Create under a spec that keeps
// the data volume replaces the workload (LIFE-7).
func (p *Provider) Create(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if err := spec.Check(); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if err := refuseUnserved(spec); err != nil {
		return v1alpha1.Workspace{}, false, err
	}

	existing, err := p.resource().Get(ctx, string(name), metav1.GetOptions{})
	switch {
	case err == nil:
		return p.createAgain(ctx, name, spec, existing)
	case !apierrors.IsNotFound(err):
		return v1alpha1.Workspace{}, false, fmt.Errorf("get sandbox %s: %w", name, err)
	}

	sandbox, err := p.sandboxFor(name, spec, modeRunning)
	if err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	created, err := p.resource().Create(ctx, sandbox, metav1.CreateOptions{})
	if err != nil {
		if apierrors.IsAlreadyExists(err) {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s was made by another creator", v1alpha1.ErrConflict, name)
		}
		if isMachineLimit(err) {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s: %w", v1alpha1.ErrMachineLimit, name, err)
		}

		return v1alpha1.Workspace{}, false, fmt.Errorf("create sandbox %s: %w", name, err)
	}
	if err := p.putPolicy(ctx, created, spec, spec); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	ws, err := p.Get(ctx, name)

	return ws, err == nil, err
}

// isMachineLimit says whether err is the place refusing a create with its 429: the cluster's
// webhook (mvmd#1079) answers metav1.Status{Code: 429, Reason: "machine-limit"} when the cluster
// holds the workspaces it allows at most, and the create waits until a slot frees (#2869). Other
// 429s and every other error are not it.
func isMachineLimit(err error) bool {
	var status *apierrors.StatusError
	if !errors.As(err, &status) {
		return false
	}
	s := status.Status()

	return s.Code == 429 && s.Reason == metav1.StatusReason("machine-limit")
}

// refuseUnserved refuses what Capabilities excludes, and the label the provider marks its Sandboxes
// with.
func refuseUnserved(spec v1alpha1.Spec) error {
	switch {
	case len(spec.Egress) > 0:
		return fmt.Errorf("%w: egress rules (NET-1): a Sandbox leaves by its EgressPolicy alone", v1alpha1.ErrUnsupported)
	case len(spec.SocketDirs) > 0:
		return fmt.Errorf("%w: socket directories: a Sandbox runs on a node, not on the caller's host", v1alpha1.ErrUnsupported)
	case spec.FromSnapshot != "":
		return errNoSnapshot
	case spec.HomeOf != "":
		return fmt.Errorf("%w: a shared data volume (SHARE-1): a Sandbox's volume is its own", v1alpha1.ErrUnsupported)
	}
	if _, ok := spec.Labels[labelWorkspace]; ok {
		return fmt.Errorf("%w: label %s is the provider's own", v1alpha1.ErrInvalid, labelWorkspace)
	}
	return checkBindings(spec)
}

// createAgain answers a Create of a name that holds a Sandbox: the same workspace when its spec is
// the same (LIFE-1), the workload replaced when only what SameData does not compare differs (LIFE-7),
// and ErrConflict for another data volume (LIFE-8), a Sandbox another creator made or a spec it
// cannot read.
func (p *Provider) createAgain(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec, existing *unstructured.Unstructured) (v1alpha1.Workspace, bool, error) {
	held, ours, err := specOf(name, existing)
	switch {
	case !ours:
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s holds a Sandbox this provider did not make", v1alpha1.ErrConflict, name)
	case err != nil:
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %w", v1alpha1.ErrConflict, err)
	case existing.GetDeletionTimestamp() != nil:
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s", v1alpha1.ErrDeleting, name)
	case !v1alpha1.SameData(held, spec):
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: %s: %s", v1alpha1.ErrConflict, name, v1alpha1.DataDifference(held, spec))
	}
	if !v1alpha1.SameSpec(held, spec) {
		if err := p.refuseAnotherDataVolume(name, existing); err != nil {
			return v1alpha1.Workspace{}, false, err
		}
	}
	// The policy is written again even for the same spec, so one a failed Create left unwritten is
	// written by the next.
	if err := p.putPolicy(ctx, existing, held, spec); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if v1alpha1.SameSpec(held, spec) {
		// A snapshot the node took of the old images after a replace ended is dropped by the next Create.
		if err := p.dropSnapshotIfStale(ctx, existing); err != nil {
			return v1alpha1.Workspace{}, false, err
		}
		ws, err := p.Get(ctx, name)
		return ws, false, err
	}
	if err := p.replace(ctx, name, held, spec, existing); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	ws, err := p.Get(ctx, name)

	return ws, false, err
}

// refuseAnotherDataVolume refuses to replace the workload of a Sandbox made under the other data
// volume. A Sandbox's claim templates cannot be changed, so the new template would either mount a claim
// the Sandbox does not have, or leave the claim it has unmounted, and ending the Pod of one made without
// a claim deletes the files in its emptyDir. The Sandbox is left as it is, running, for whoever moves
// the files.
func (p *Provider) refuseAnotherDataVolume(name v1alpha1.Name, existing *unstructured.Unstructured) error {
	held := DataVolumeNone
	claims, _, _ := unstructured.NestedSlice(existing.Object, "spec", "volumeClaimTemplates")
	for _, c := range claims {
		m, _ := c.(map[string]any)
		if template, _, _ := unstructured.NestedString(m, "metadata", "name"); template == dataClaim {
			held = DataVolumeClaim
		}
	}
	if held == p.cfg.DataVolume {
		return nil
	}

	return fmt.Errorf("%w: %s was made under data volume %q and the place now sets %q, so its workload is not replaced: "+
		"copy the files under its data path out, delete the Sandbox and copy them into the one made in its place, "+
		"or set data volume %q back", v1alpha1.ErrUnsupported, name, held, p.cfg.DataVolume, held)
}

// replace gives the workspace a workload of spec in place of held's and keeps its data volume (LIFE-7).
// agent-sandbox makes a Pod from the template only when the Sandbox has none, so the Sandbox is
// suspended with the new template, which ends its Pod and keeps its claim, and set running once the Pod
// is gone. Where the template changes, the node's suspend snapshot is dropped: the node makes a Pod from
// it with the old memory, and none at all under other images. Under data volume none the snapshot holds
// the only copy of the files, so it is dropped where the images change and no other time.
func (p *Provider) replace(ctx context.Context, name v1alpha1.Name, held, spec v1alpha1.Spec, existing *unstructured.Unstructured) error {
	next, err := p.sandboxFor(name, spec, modeSuspended)
	if err != nil {
		return err
	}
	template, _, _ := unstructured.NestedMap(next.Object, "spec", "podTemplate")
	// discard drops any snapshot the node records; remove drops the one it holds now.
	var discard, remove bool
	if p.cfg.DataVolume == DataVolumeNone {
		remove = !slices.Equal(templateImages(existing.Object), templateImages(next.Object))
	} else {
		before, err := p.podTemplate(name, held)
		if err != nil {
			return err
		}
		current, _, _ := unstructured.NestedMap(existing.Object, "spec", "podTemplate")
		discard = templateChanged(current, before, template)
		remove = discard
	}
	// One JSON patch replaces the template and the labels whole, so nothing of the old workload's
	// stays, and suspends the Sandbox in the same write.
	patch := []jsonPatchOp{
		{Op: "add", Path: "/metadata/labels", Value: next.GetLabels()},
		{Op: "add", Path: "/metadata/annotations/" + jsonPointerToken(annotationSpec), Value: next.GetAnnotations()[annotationSpec]},
		{Op: "add", Path: "/spec/podTemplate", Value: template},
		{Op: "add", Path: "/spec/operatingMode", Value: modeSuspended},
	}
	if _, ok := existing.GetAnnotations()[annotationSuspendSnapshot]; ok && remove {
		patch = append(patch, jsonPatchOp{Op: "remove", Path: "/metadata/annotations/" + jsonPointerToken(annotationSuspendSnapshot)})
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		return fmt.Errorf("encode patch: %w", err)
	}
	if _, err := p.resource().Patch(ctx, string(name), types.JSONPatchType, raw, metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("replace the workload of %s: %w", name, err)
	}
	if err := p.awaitSuspended(ctx, name); err != nil {
		return err
	}
	// The node snapshots the old Pod as it ends, which can be after the patch above ran, so the record
	// is dropped or judged again here.
	drop := p.dropStaleSnapshot
	if discard {
		drop = p.dropSnapshot
	}
	if err := drop(ctx, name); err != nil {
		return err
	}

	return p.setMode(ctx, name, modeRunning)
}

// dropStaleSnapshot removes the Sandbox's suspend snapshot where it was taken of images other than its
// template's now, since the node refuses to make a Pod from it. The snapshot names the image of each
// container and image volume it holds under its name; a record that does not name them is kept, as the
// node's to judge.
func (p *Provider) dropStaleSnapshot(ctx context.Context, name v1alpha1.Name) error {
	sandbox, err := p.resource().Get(ctx, string(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
	}
	if err != nil {
		return fmt.Errorf("get sandbox %s: %w", name, err)
	}

	return p.dropSnapshotIfStale(ctx, sandbox)
}

func (p *Provider) dropSnapshotIfStale(ctx context.Context, sandbox *unstructured.Unstructured) error {
	if !snapshotIsStale(sandbox) {
		return nil
	}

	return p.dropSnapshot(ctx, v1alpha1.Name(sandbox.GetName()))
}

// dropSnapshot removes the Sandbox's suspend snapshot, where it holds one.
func (p *Provider) dropSnapshot(ctx context.Context, name v1alpha1.Name) error {
	err := p.mergePatch(ctx, name, map[string]any{"metadata": map[string]any{"annotations": map[string]any{annotationSuspendSnapshot: nil}}})
	if err != nil {
		return fmt.Errorf("drop the suspend snapshot of %s: %w", name, err)
	}

	return nil
}

// snapshotIsStale says whether the Sandbox holds a suspend snapshot that names an image its template
// does not hold under that name.
func snapshotIsStale(sandbox *unstructured.Unstructured) bool {
	raw, held := sandbox.GetAnnotations()[annotationSuspendSnapshot]
	if !held {
		return false
	}
	var snapshot struct {
		Images map[string]string `json:"images"`
	}
	if json.Unmarshal([]byte(raw), &snapshot) != nil {
		return false
	}
	template := map[string]string{}
	containers, _, _ := unstructured.NestedSlice(sandbox.Object, "spec", "podTemplate", "spec", "containers")
	for _, c := range containers {
		m, _ := c.(map[string]any)
		name, _, _ := unstructured.NestedString(m, "name")
		image, _, _ := unstructured.NestedString(m, "image")
		template[name] = image
	}
	volumes, _, _ := unstructured.NestedSlice(sandbox.Object, "spec", "podTemplate", "spec", "volumes")
	for _, v := range volumes {
		m, _ := v.(map[string]any)
		name, _, _ := unstructured.NestedString(m, "name")
		if image, ok, _ := unstructured.NestedString(m, "image", "reference"); ok {
			template[name] = image
		}
	}
	// The node records an image by its digest alone, the template by its whole reference.
	for name, image := range snapshot.Images {
		if got, ok := template[name]; !ok || got != image && !strings.HasSuffix(got, "@"+image) {
			return true
		}
	}

	return false
}

// templateImages are the images of a Sandbox's Pod template, its containers' and its image volumes', in
// the order the template names them.
func templateImages(sandbox map[string]any) []string {
	var images []string
	containers, _, _ := unstructured.NestedSlice(sandbox, "spec", "podTemplate", "spec", "containers")
	for _, c := range containers {
		image, _, _ := unstructured.NestedString(c.(map[string]any), "image")
		images = append(images, image)
	}
	volumes, _, _ := unstructured.NestedSlice(sandbox, "spec", "podTemplate", "spec", "volumes")
	for _, v := range volumes {
		image, _, _ := unstructured.NestedString(v.(map[string]any), "image", "reference")
		images = append(images, image)
	}

	return images
}

// awaitSuspended waits until agent-sandbox reports the Sandbox's Pod gone, within SettleTimeout.
func (p *Provider) awaitSuspended(ctx context.Context, name v1alpha1.Name) error {
	every := p.pollEvery
	if every <= 0 {
		every = 250 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, p.cfg.SettleTimeout)
	defer cancel()
	for {
		sandbox, err := p.resource().Get(ctx, string(name), metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("get sandbox %s: %w", name, err)
		}
		if c, ok := conditionsOf(sandbox)[conditionSuspended]; ok && c.Status == metav1.ConditionTrue {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("replace the workload of %s: its Pod did not end within %s: %w", name, p.cfg.SettleTimeout, ctx.Err())
		case <-time.After(every):
		}
	}
}

// jsonPatchOp is one operation of an RFC 6902 JSON patch.
type jsonPatchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// jsonPointerToken escapes s as one token of an RFC 6901 JSON pointer.
func jsonPointerToken(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

func (p *Provider) mergePatch(ctx context.Context, name v1alpha1.Name, patch map[string]any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return fmt.Errorf("encode patch: %w", err)
	}
	if _, err := p.resource().Patch(ctx, string(name), types.MergePatchType, raw, metav1.PatchOptions{}); err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
		}

		return fmt.Errorf("patch sandbox %s: %w", name, err)
	}

	return nil
}

func (p *Provider) setMode(ctx context.Context, name v1alpha1.Name, mode string) error {
	return p.mergePatch(ctx, name, map[string]any{"spec": map[string]any{"operatingMode": mode}})
}

// record returns the workspace's Sandbox and the spec it holds, ErrNotFound where the name holds
// none of this provider's.
func (p *Provider) record(ctx context.Context, name v1alpha1.Name) (*unstructured.Unstructured, v1alpha1.Spec, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, v1alpha1.Spec{}, err
	}
	sandbox, err := p.resource().Get(ctx, string(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, v1alpha1.Spec{}, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
	}
	if err != nil {
		return nil, v1alpha1.Spec{}, fmt.Errorf("get sandbox %s: %w", name, err)
	}
	spec, ours, err := specOf(name, sandbox)
	if !ours {
		return nil, v1alpha1.Spec{}, fmt.Errorf("%w: %s", v1alpha1.ErrNotFound, name)
	}
	if err != nil {
		return nil, v1alpha1.Spec{}, err
	}

	return sandbox, spec, nil
}

// Get returns the workspace name.
func (p *Provider) Get(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	sandbox, spec, err := p.record(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}

	ws := workspaceOf(name, spec, sandbox)
	if ws.Status.Phase == v1alpha1.PhasePending && p.waitsForRoom(ctx, sandbox) {
		ws.Status.Reason = v1alpha1.PendingNoRoom
	}

	return ws, nil
}

// waitsForRoom is whether the cluster finds no node for the Sandbox's Pod, which agent-sandbox's
// conditions do not say. A Pod that is not read leaves the Sandbox's own reason.
func (p *Provider) waitsForRoom(ctx context.Context, sandbox *unstructured.Unstructured) bool {
	if p.kube == nil {
		return false
	}
	pod, err := p.kube.CoreV1().Pods(p.cfg.Namespace).Get(ctx, podOf(sandbox), metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			p.cfg.Log.Warn("the Pod of a pending Sandbox is not read, so why it waits is not known",
				"sandbox", sandbox.GetName(), "error", err)
		}
		return false
	}

	return podguest.WaitsForRoom(pod)
}

// List returns every workspace of the provider's namespace, ordered by name.
func (p *Provider) List(ctx context.Context) ([]v1alpha1.Workspace, error) {
	list, err := p.resource().List(ctx, metav1.ListOptions{LabelSelector: labelWorkspace})
	if err != nil {
		return nil, fmt.Errorf("list sandboxes: %w", err)
	}
	out := make([]v1alpha1.Workspace, 0, len(list.Items))
	for i := range list.Items {
		sandbox := &list.Items[i]
		name := v1alpha1.Name(sandbox.GetName())
		spec, ours, err := specOf(name, sandbox)
		if !ours {
			continue
		}
		if err != nil {
			p.cfg.Log.Warn("a Sandbox whose record of its workspace cannot be read is left out of the list",
				"sandbox", sandbox.GetName(), "error", err)
			continue
		}
		out = append(out, workspaceOf(name, spec, sandbox))
	}
	slices.SortFunc(out, func(a, b v1alpha1.Workspace) int { return strings.Compare(string(a.Name), string(b.Name)) })

	return out, nil
}

// Labels returns the labels of every workspace of the provider's namespace, by name. It reads no record, so
// a workspace List leaves out is among them.
func (p *Provider) Labels(ctx context.Context) (map[v1alpha1.Name]map[string]string, error) {
	list, err := p.resource().List(ctx, metav1.ListOptions{LabelSelector: labelWorkspace})
	if err != nil {
		return nil, fmt.Errorf("list sandboxes: %w", err)
	}
	out := make(map[v1alpha1.Name]map[string]string, len(list.Items))
	for i := range list.Items {
		if labels := list.Items[i].GetLabels(); labels[labelWorkspace] == list.Items[i].GetName() {
			out[v1alpha1.Name(list.Items[i].GetName())] = labels
		}
	}

	return out, nil
}

// workspaceOf is the workspace as a read answers it, each env value redacted (LIFE-2).
func workspaceOf(name v1alpha1.Name, spec v1alpha1.Spec, sandbox *unstructured.Unstructured) v1alpha1.Workspace {
	for k := range spec.Env {
		spec.Env[k] = v1alpha1.Redacted
	}

	return v1alpha1.Workspace{Name: name, Spec: spec, Status: statusOf(sandbox)}
}

// statusOf reads the workspace's phase from the Sandbox's operating mode and the conditions
// agent-sandbox computed for it: Ready is running, Suspended is stopped, a failed Pod that is not
// made again is failed. A Sandbox the controller has not yet seen as it now is, is pending or
// stopping.
func statusOf(sandbox *unstructured.Unstructured) v1alpha1.Status {
	if sandbox.GetDeletionTimestamp() != nil {
		return v1alpha1.Status{Phase: v1alpha1.PhaseStopping, Reason: "deleting"}
	}
	conditions := conditionsOf(sandbox)
	if modeOf(sandbox) == modeSuspended {
		if c, ok := conditions[conditionSuspended]; ok && c.Status == metav1.ConditionTrue {
			return v1alpha1.Status{Phase: v1alpha1.PhaseStopped}
		}

		return v1alpha1.Status{Phase: v1alpha1.PhaseStopping}
	}
	if c, ok := conditions[conditionReady]; ok && c.Status == metav1.ConditionTrue {
		return v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
	}
	if c, ok := conditions[conditionFinished]; ok && c.Status == metav1.ConditionTrue && c.Reason == reasonPodFailed {
		return v1alpha1.Status{Phase: v1alpha1.PhaseFailed, Reason: reasonOf(c)}
	}
	if c, ok := conditions[conditionReady]; ok {
		return v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: reasonOf(c)}
	}

	return v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "agent-sandbox has not reported on it yet"}
}

func reasonOf(c metav1.Condition) string {
	return strings.TrimSpace(c.Reason + " " + c.Message)
}

// Start sets the Sandbox running (LIFE-3).
func (p *Provider) Start(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	if sandbox.GetDeletionTimestamp() != nil {
		return v1alpha1.Workspace{}, fmt.Errorf("%w: %s", v1alpha1.ErrDeleting, name)
	}
	if modeOf(sandbox) != modeRunning {
		if err := p.dropSnapshotIfStale(ctx, sandbox); err != nil {
			return v1alpha1.Workspace{}, err
		}
		if err := p.setMode(ctx, name, modeRunning); err != nil {
			return v1alpha1.Workspace{}, err
		}
	}

	return p.Get(ctx, name)
}

// Stop suspends the Sandbox, which ends its Pod and keeps its claim (LIFE-3). The Pod ends with the
// grace the place configured, StopGrace: agent-sandbox deletes it with its own termination grace,
// and grace is not carried (bot ADR 0095 item 4).
func (p *Provider) Stop(ctx context.Context, name v1alpha1.Name, _ time.Duration) (v1alpha1.Workspace, error) {
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	if modeOf(sandbox) != modeSuspended {
		if err := p.setMode(ctx, name, modeSuspended); err != nil {
			return v1alpha1.Workspace{}, err
		}
	}

	return p.Get(ctx, name)
}

// Ended is whether the Sandbox is suspended and its Pod is known to be gone: agent-sandbox says so of it, and the API server holds no such Pod. One that ends, or whose node does not answer, is still there.
func (p *Provider) Ended(ctx context.Context, name v1alpha1.Name) (bool, error) {
	if p.kube == nil {
		return false, errors.New("the provider reads no Pods")
	}
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return false, err
	}
	suspended, reported := conditionsOf(sandbox)[conditionSuspended]
	if modeOf(sandbox) != modeSuspended || !reported || suspended.Status != metav1.ConditionTrue {
		return false, nil
	}
	_, err = p.kube.CoreV1().Pods(p.cfg.Namespace).Get(ctx, podOf(sandbox), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get the Pod of %s: %w", name, err)
	}

	return false, nil
}

// Delete deletes the Sandbox; Kubernetes' garbage collector deletes its Pod and its data volume's
// claim, which agent-sandbox made owned by it (LIFE-4).
func (p *Provider) Delete(ctx context.Context, name v1alpha1.Name) error {
	if _, _, err := p.record(ctx, name); err != nil {
		if errors.Is(err, v1alpha1.ErrNotFound) {
			return nil
		}

		return err
	}
	err := p.resource().Delete(ctx, string(name), metav1.DeleteOptions{PropagationPolicy: ptr.To(metav1.DeletePropagationBackground)})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete sandbox %s: %w", name, err)
	}

	return nil
}
