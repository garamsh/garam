package sandboxworkspace

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

const (
	// labelWorkspace marks a Sandbox as a workspace of this provider and holds the workspace's name.
	// A Sandbox that lacks it is not the provider's, whatever its name.
	labelWorkspace = "bot.garam.sh/workspace"
	// annotationSpec holds the spec a workspace was created with, as JSON, on its Sandbox.
	annotationSpec = "bot.garam.sh/spec"
	// annotationPodName is agent-sandbox's record of the Pod a Sandbox adopted from a warm pool; a
	// Sandbox without it has the Pod of its own name.
	annotationPodName = "agents.x-k8s.io/pod-name"
	// annotationSuspendSnapshot is the snapshot the node's agent keeps of a suspended Sandbox's Pod, which
	// it makes the Pod from again only under the same images.
	annotationSuspendSnapshot = "sandbox.garam.sh/suspend-snapshot"

	containerName = "workspace"
	// dataClaim is the name of the Sandbox's one volume claim template, the data volume; agent-sandbox
	// names its claim data-<sandbox> and its Pod volume data.
	dataClaim = "data"
	// scratchVolume is the name of the emptyDir that holds /workspace where the place keeps no claim.
	scratchVolume = "workspace"

	modeRunning   = "Running"
	modeSuspended = "Suspended"

	conditionReady     = "Ready"
	conditionSuspended = "Suspended"
	conditionFinished  = "Finished"
	reasonPodFailed    = "PodFailed"
)

// objectLabels are a workspace's labels: the caller's, and labelWorkspace, which the caller may not
// set (LABEL-1).
func objectLabels(name v1alpha1.Name, spec v1alpha1.Spec) map[string]string {
	labels := maps.Clone(spec.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[labelWorkspace] = string(name)

	return labels
}

// sandboxFor is the Sandbox of the workspace name under spec, in mode.
func (p *Provider) sandboxFor(name v1alpha1.Name, spec v1alpha1.Spec, mode string) (*unstructured.Unstructured, error) {
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("encode spec: %w", err)
	}
	template, err := p.podTemplate(name, spec)
	if err != nil {
		return nil, err
	}
	sandbox := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": sandboxes.GroupVersion().String(),
		"kind":       "Sandbox",
		"spec": map[string]any{
			"operatingMode": mode,
			"podTemplate":   template,
		},
	}}
	if p.cfg.DataVolume == DataVolumeClaim {
		claimSpec := corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: *resource.NewQuantity(int64(spec.Resources.DiskBytes), resource.BinarySI)},
			},
		}
		if p.cfg.StorageClass != "" {
			claimSpec.StorageClassName = ptr.To(p.cfg.StorageClass)
		}
		claim, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&claimSpec)
		if err != nil {
			return nil, fmt.Errorf("encode the data volume's claim: %w", err)
		}
		sandbox.Object["spec"].(map[string]any)["volumeClaimTemplates"] = []any{map[string]any{
			"metadata": map[string]any{"name": dataClaim},
			"spec":     claim,
		}}
	}
	sandbox.SetName(string(name))
	sandbox.SetNamespace(p.cfg.Namespace)
	sandbox.SetLabels(objectLabels(name, spec))
	sandbox.SetAnnotations(map[string]string{annotationSpec: string(raw)})

	return sandbox, nil
}

// podTemplate is the Sandbox's podTemplate for spec: the workspace container under the place's
// RuntimeClass, the data volume at DataPath, a claim or else an emptyDir of the disk's size beside the same size as an ephemeral-storage limit, and the file helper beside it. It names no probe, which
// mvmd's admission refuses on its RuntimeClasses (mvmd ADR 0118 item 2), and no volume of the data
// claim's, which agent-sandbox adds.
func (p *Provider) podTemplate(name v1alpha1.Name, spec v1alpha1.Spec) (map[string]any, error) {
	env := make([]corev1.EnvVar, 0, len(spec.Env))
	for k, v := range spec.Env {
		env = append(env, corev1.EnvVar{Name: k, Value: v})
	}
	sort.Slice(env, func(i, j int) bool { return env[i].Name < env[j].Name })
	ports := make([]corev1.ContainerPort, 0, len(spec.Ports))
	for _, port := range spec.Ports {
		ports = append(ports, corev1.ContainerPort{ContainerPort: int32(port), Protocol: corev1.ProtocolTCP})
	}
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    *resource.NewQuantity(int64(spec.Resources.CPU), resource.DecimalSI),
		corev1.ResourceMemory: *resource.NewQuantity(int64(spec.Resources.MemoryBytes), resource.BinarySI),
	}
	limits := resources
	if p.cfg.DataVolume == DataVolumeNone {
		limits = corev1.ResourceList{
			corev1.ResourceCPU:              resources[corev1.ResourceCPU],
			corev1.ResourceMemory:           resources[corev1.ResourceMemory],
			corev1.ResourceEphemeralStorage: *resource.NewQuantity(int64(spec.Resources.DiskBytes), resource.BinarySI),
		}
	}
	locked := &corev1.SecurityContext{
		RunAsNonRoot:             ptr.To(true),
		AllowPrivilegeEscalation: ptr.To(false),
		Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
	mounts := []corev1.VolumeMount{{Name: podguest.HelperVolume, MountPath: podguest.HelperDir, ReadOnly: true}}
	if p.cfg.DataVolume == DataVolumeClaim {
		mounts = append([]corev1.VolumeMount{{Name: dataClaim, MountPath: v1alpha1.DataPath}}, mounts...)
	}
	volumes := []corev1.Volume{podguest.HelperImageVolume(p.cfg.HelperImage)}
	if p.cfg.DataVolume == DataVolumeNone {
		// An emptyDir is a directory of the VM's root disk that the runtime makes open to every uid,
		// and it is mounted whether or not the image has /workspace, so the non-root helper and agent
		// write there whatever the image holds (ADR 0126).
		mounts = append([]corev1.VolumeMount{{Name: scratchVolume, MountPath: v1alpha1.DataPath}}, mounts...)
		volumes = append(volumes, corev1.Volume{Name: scratchVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
			SizeLimit: resource.NewQuantity(int64(spec.Resources.DiskBytes), resource.BinarySI),
		}}})
	}
	var affinity *corev1.Affinity
	if len(p.cfg.Nodes) > 0 {
		affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
			NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: []corev1.NodeSelectorRequirement{
				{Key: corev1.LabelHostname, Operator: corev1.NodeSelectorOpIn, Values: p.cfg.Nodes},
			}}},
		}}}
	}
	podSpec := corev1.PodSpec{
		Affinity:                      affinity,
		RuntimeClassName:              ptr.To(p.cfg.RuntimeClass),
		RestartPolicy:                 corev1.RestartPolicyAlways,
		AutomountServiceAccountToken:  ptr.To(false),
		EnableServiceLinks:            ptr.To(false),
		TerminationGracePeriodSeconds: ptr.To(int64(p.cfg.StopGrace.Seconds())),
		SecurityContext:               &corev1.PodSecurityContext{RunAsNonRoot: ptr.To(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Containers: []corev1.Container{{
			Name:            containerName,
			Image:           spec.Image,
			Env:             env,
			Ports:           ports,
			Resources:       corev1.ResourceRequirements{Requests: resources, Limits: limits},
			VolumeMounts:    mounts,
			SecurityContext: locked,
		}},
		Volumes: volumes,
	}
	encoded, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&podSpec)
	if err != nil {
		return nil, fmt.Errorf("encode the pod template: %w", err)
	}
	labels := map[string]any{}
	for k, v := range objectLabels(name, spec) {
		labels[k] = v
	}

	// Every Pod names its workspace's policy, since SetEgress may write one without a new Pod. A Pod whose
	// policy its namespace does not hold reaches no host through the gateway (specs/sandbox-capabilities).
	metadata := map[string]any{
		"labels": labels, "annotations": map[string]any{annotationEgressPolicy: string(name)},
	}

	return map[string]any{"metadata": metadata, "spec": encoded}, nil
}

// specOf returns the spec the Sandbox records, and whether it is a workspace of this provider's
// named name: a Sandbox another creator made under that name is not.
func specOf(name v1alpha1.Name, sandbox *unstructured.Unstructured) (v1alpha1.Spec, bool, error) {
	if sandbox.GetLabels()[labelWorkspace] != string(name) {
		return v1alpha1.Spec{}, false, nil
	}
	var spec v1alpha1.Spec
	if err := json.Unmarshal([]byte(sandbox.GetAnnotations()[annotationSpec]), &spec); err != nil {
		return v1alpha1.Spec{}, true, fmt.Errorf("sandbox %s: decode the spec it holds: %w", name, err)
	}

	return spec, true, nil
}

// modeOf is the Sandbox's operating mode, Running where it names none (agent-sandbox's default).
func modeOf(sandbox *unstructured.Unstructured) string {
	mode, _, _ := unstructured.NestedString(sandbox.Object, "spec", "operatingMode")
	if mode == "" {
		return modeRunning
	}

	return mode
}

// podOf is the name of the Sandbox's Pod.
func podOf(sandbox *unstructured.Unstructured) string {
	if pod := sandbox.GetAnnotations()[annotationPodName]; pod != "" {
		return pod
	}

	return sandbox.GetName()
}

// conditionsOf returns the Sandbox's conditions that agent-sandbox computed for its current
// generation; one computed for an earlier generation says nothing of what the Sandbox now asks.
func conditionsOf(sandbox *unstructured.Unstructured) map[string]metav1.Condition {
	raw, _, _ := unstructured.NestedSlice(sandbox.Object, "status", "conditions")
	current := map[string]metav1.Condition{}
	for _, item := range raw {
		object, ok := item.(map[string]any)
		if !ok {
			continue
		}
		var c metav1.Condition
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(object, &c); err != nil {
			continue
		}
		if c.ObservedGeneration == sandbox.GetGeneration() {
			current[c.Type] = c
		}
	}

	return current
}
