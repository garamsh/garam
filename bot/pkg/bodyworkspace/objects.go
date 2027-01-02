package bodyworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// The containers of a body. Each tool server has one more, toolsPrefix and its number.
const (
	containerCore     = "core"
	containerLauncher = "launcher"
	containerAdapter  = "adapter"
	containerBrain    = "brain"
	containerComputer = "computer"
	// containerAnswers has Adam's part for the host, by which the brain says its answer.
	containerAnswers = "answers"
	toolsPrefix      = "tools-"
)

func toolsContainer(i int) string { return toolsPrefix + strconv.Itoa(i) }

// The users of a body's containers. Our own programs share one, and with it the body's folder; each
// plugin has another, so that none counts for or reaches the processes of a second. A Pod with a user
// namespace has the users to 65535, of which 65534 is what it sees for everyone outside.
const (
	userOurs     int64 = 65532
	userBrain    int64 = 60001
	userComputer int64 = 60002
	userAnswers  int64 = 60003
	userTools    int64 = 60010
)

const (
	// labelWorkspace marks each object of a body and holds its workspace's name.
	labelWorkspace = "bot.garam.sh/workspace"
	// annotationForm holds the hash of the form a Pod was made in, so that a changed one is seen.
	annotationForm = "bot.garam.sh/body-form"

	programs = "/usr/libexec/adam/"
	// bodyDir is the body's folder, which holds the conversations'. It is short, since Adam's launcher takes a
	// socket's path of 103 bytes at most, and one in a conversation's folder has 98.
	bodyDir = "/body"
	// gatewayDir is where a container has its door to the node's gateway (mica ADR 0261).
	gatewayDir    = "/run/sandbox/gateway"
	gatewaySocket = gatewayDir + "/gateway.sock"
	gatewayCA     = gatewayDir + "/ca.pem"
	gatewayDriver = "gateway-socket.sandbox.garam.sh"

	// keyName is what the brain knows its model's key by.
	keyName = "model"
	// KeyItem is the item of a model route's Secret that holds the key.
	KeyItem = "key"

	// specVariable holds Adam's spec in the adapter's container. What the adapter calls in the computer, and
	// what it sends as its token there, are in it as the settings and the secret of the plugin "computer".
	specVariable = "ADAM_SPEC"

	volumeBody  = "body"
	volumeKey   = "brain-key"
	volumeFiles = "adapter-files"
)

var egressPolicies = schema.GroupVersionResource{Group: "sandbox.garam.sh", Version: "v1alpha1", Resource: "egresspolicies"}

func labelsOf(name v1alpha1.Name) map[string]string {
	return map[string]string{labelWorkspace: string(name)}
}

// IdentityOf is the name of the ServiceAccount of the body of name, and of its Role and RoleBinding.
func IdentityOf(name v1alpha1.Name) string { return "body." + string(name) }

// policyOf is the name of the EgressPolicy of a container of the body of name. A DNS label holds no dot, so
// it is no model route's.
func policyOf(name v1alpha1.Name, container string) string { return string(name) + "." + container }

// podOf is the Pod of the body of name.
func (p *Provider) podOf(name v1alpha1.Name, body Body) (*corev1.Pod, error) {
	spec, err := p.specOf(name, body)
	if err != nil {
		return nil, err
	}
	route := p.cfg.Routes[body.Route]
	pod := &corev1.Pod{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
		ObjectMeta: metav1.ObjectMeta{Name: string(name), Namespace: p.cfg.Namespace, Labels: labelsOf(name)},
		Spec: corev1.PodSpec{
			RestartPolicy:                 corev1.RestartPolicyAlways,
			ServiceAccountName:            IdentityOf(name),
			AutomountServiceAccountToken:  ptr.To(false),
			EnableServiceLinks:            ptr.To(false),
			HostUsers:                     ptr.To(false),
			ShareProcessNamespace:         ptr.To(false),
			TerminationGracePeriodSeconds: ptr.To(int64(30)),
			NodeSelector:                  p.cfg.NodeSelector,
			Tolerations:                   p.cfg.Tolerations,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: ptr.To(true), RunAsUser: ptr.To(userOurs), RunAsGroup: ptr.To(userOurs), FSGroup: ptr.To(userOurs),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Volumes: []corev1.Volume{
				{Name: volumeBody, VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: string(name)}}},
				memoryVolume(volumeFiles, "4Mi"),
				{Name: volumeKey, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
					SecretName: route.Secret, Items: []corev1.KeyToPath{{Key: KeyItem, Path: keyName}}}}},
				doorVolume(containerAdapter, policyOf(name, containerAdapter)),
			},
		},
	}
	// The adapter alone can write which conversation is open. The core and the launcher share its user, so the
	// mounts hold this.
	folders := []corev1.VolumeMount{
		{Name: volumeBody, MountPath: bodyDir + "/" + conversationfolder.Parent, SubPath: conversationfolder.Parent},
		{Name: volumeBody, MountPath: bodyDir + "/" + conversationfolder.Hold, SubPath: conversationfolder.Hold, ReadOnly: true},
	}
	core := container(containerCore, p.cfg.Image, userOurs, "200m", "64Mi", "512Mi")
	core.Command = []string{"/body-hold", "--part=core", "--body=" + bodyDir}
	core.VolumeMounts = folders

	const wrappers = "/run/adam/wrappers"
	launcher := container(containerLauncher, p.cfg.Image, userOurs, "50m", "32Mi", "256Mi")
	launcher.Command = []string{"/body-hold", "--part=launcher", "--body=" + bodyDir, "--wrappers=" + wrappers}
	launcher.VolumeMounts = slices.Clone(folders)

	adapter := container(containerAdapter, p.cfg.Image, userOurs, "50m", "64Mi", "256Mi")
	adapter.Command = []string{"/body-adapter", "--body=" + bodyDir, "--gateway=" + gatewaySocket}
	adapter.Env = []corev1.EnvVar{{Name: specVariable, Value: escapeVariables(string(spec))}}
	adapter.VolumeMounts = []corev1.VolumeMount{
		{Name: volumeBody, MountPath: bodyDir}, {Name: volumeFiles, MountPath: access.TokenDir[:len(access.TokenDir)-1]}, doorMount(containerAdapter),
	}

	plugins := []corev1.Container{
		pluginContainer(containerBrain, p.cfg.Image, userBrain, "512Mi"),
		pluginContainer(containerComputer, p.cfg.Image, userComputer, "256Mi"),
		answersContainer(p.cfg.Image),
	}
	plugins[0].VolumeMounts = append(plugins[0].VolumeMounts,
		corev1.VolumeMount{Name: volumeKey, MountPath: "/run/adam/keys", ReadOnly: true})
	for i := range body.Tools {
		plugins = append(plugins, pluginContainer(toolsContainer(i), p.cfg.Image, userTools+int64(i), "256Mi"))
	}
	for _, plugin := range plugins {
		launcher.VolumeMounts = append(launcher.VolumeMounts,
			corev1.VolumeMount{Name: plugin.Name + "-wrapper", MountPath: wrappers + "/" + plugin.Name})
		policy := policyOf(name, plugin.Name)
		if plugin.Name == containerBrain {
			policy = route.EgressPolicy
		}
		pod.Spec.Volumes = append(pod.Spec.Volumes,
			corev1.Volume{Name: plugin.Name + "-wrapper", VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr.To(resource.MustParse("1Mi"))}}},
			memoryVolume(plugin.Name+"-tmp", "128Mi"))
		if plugin.Name != containerAnswers {
			pod.Spec.Volumes = append(pod.Spec.Volumes, doorVolume(plugin.Name, policy))
		}
	}
	pod.Spec.Containers = append([]corev1.Container{core, launcher, adapter}, plugins...)
	form, err := json.Marshal(pod)
	if err != nil {
		return nil, fmt.Errorf("encode the body's Pod: %w", err)
	}
	sum := sha256.Sum256(form)
	pod.Annotations = map[string]string{annotationForm: hex.EncodeToString(sum[:])}

	return pod, nil
}

// escapeVariables keeps the kubelet from reading a $(NAME) in a value as a variable's.
func escapeVariables(value string) string {
	out := make([]byte, 0, len(value))
	for i := range len(value) {
		if value[i] == '$' {
			out = append(out, '$')
		}
		out = append(out, value[i])
	}

	return string(out)
}

func container(name, image string, user int64, cpu, memory, limit string) corev1.Container {
	return corev1.Container{
		Name: name, Image: image,
		TerminationMessagePath:   corev1.TerminationMessagePathDefault,
		TerminationMessagePolicy: corev1.TerminationMessageReadFile,
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory)},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)},
		},
		SecurityContext: &corev1.SecurityContext{
			RunAsUser: ptr.To(user), AllowPrivilegeEscalation: ptr.To(false), ReadOnlyRootFilesystem: ptr.To(true),
			Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
	}
}

// pluginContainer is the container of one plugin, started by Adam's wrapper. It mounts nothing of another.
func pluginContainer(name, image string, user int64, limit string) corev1.Container {
	c := container(name, image, user, "50m", "64Mi", limit)
	last := "--ca=" + gatewayCA
	if name == containerBrain {
		last = "--key=" + keyName + "=/run/adam/keys/" + keyName
	}
	c.Command = []string{
		programs + "adam-wrapper", "--plugin=" + name, "--socket=/run/adam/launcher/launcher.sock",
		"--gateway=" + gatewaySocket, last,
	}
	c.VolumeMounts = []corev1.VolumeMount{
		{Name: name + "-wrapper", MountPath: "/run/adam/launcher", ReadOnly: true},
		{Name: name + "-tmp", MountPath: "/tmp"},
		doorMount(name),
	}

	return c
}

// answersContainer is the container of the part for the host. It reaches no address, so it has no door,
// which Adam's wrapper refuses where the box of a part names no host.
func answersContainer(image string) corev1.Container {
	c := pluginContainer(containerAnswers, image, userAnswers, "64Mi")
	c.Resources.Requests = corev1.ResourceList{
		corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi"),
	}
	c.Command = c.Command[:3]
	c.VolumeMounts = c.VolumeMounts[:2]

	return c
}

func memoryVolume(name, size string) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
		Medium: corev1.StorageMediumMemory, SizeLimit: ptr.To(resource.MustParse(size))}}}
}

func doorVolume(container, policy string) corev1.Volume {
	return corev1.Volume{Name: container + "-gateway", VolumeSource: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{
		Driver: gatewayDriver, ReadOnly: ptr.To(true), VolumeAttributes: map[string]string{"egressPolicy": policy}}}}
}

func doorMount(container string) corev1.VolumeMount {
	return corev1.VolumeMount{Name: container + "-gateway", MountPath: gatewayDir, ReadOnly: true}
}

// claimOf is the claim of the body's folder.
func (p *Provider) claimOf(name v1alpha1.Name) *corev1.PersistentVolumeClaim {
	claim := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: string(name), Namespace: p.cfg.Namespace, Labels: labelsOf(name)},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceStorage: *resource.NewQuantity(p.cfg.VolumeBytes, resource.BinarySI)}},
		},
	}
	if p.cfg.StorageClass != "" {
		claim.Spec.StorageClassName = ptr.To(p.cfg.StorageClass)
	}

	return claim
}

func (p *Provider) accountOf(name v1alpha1.Name) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta:                   metav1.ObjectMeta{Name: IdentityOf(name), Namespace: p.cfg.Namespace, Labels: labelsOf(name)},
		AutomountServiceAccountToken: ptr.To(false),
	}
}

// roleOf gives what the body does at the node API, on its one computer (mica ADR 0125).
func (p *Provider) roleOf(name v1alpha1.Name) *rbacv1.Role {
	rule := func(resource string, verbs ...string) rbacv1.PolicyRule {
		return rbacv1.PolicyRule{
			APIGroups: []string{"agents.x-k8s.io"}, Resources: []string{resource}, ResourceNames: []string{string(name)}, Verbs: verbs,
		}
	}

	return &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: IdentityOf(name), Namespace: p.cfg.ComputerNamespace, Labels: labelsOf(name)},
		Rules:      []rbacv1.PolicyRule{rule("sandboxes/exec", "create"), rule("sandboxes/files", "get", "update")},
	}
}

func (p *Provider) bindingOf(name v1alpha1.Name) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: IdentityOf(name), Namespace: p.cfg.ComputerNamespace, Labels: labelsOf(name)},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: IdentityOf(name)},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: IdentityOf(name), Namespace: p.cfg.Namespace}},
	}
}

// policiesOf are the EgressPolicies of the body's containers: each opens the one host its container calls,
// with the one token it uses. The brain's is the route's, which is the place's. A name is in hosts too,
// since MICA opens an address inside the cluster only for a host named there.
func (p *Provider) policiesOf(name v1alpha1.Name, body Body) ([]*unstructured.Unstructured, error) {
	addresses := map[string]string{containerAdapter: body.Computer.URL, containerComputer: body.Computer.URL}
	containers := []string{containerAdapter, containerComputer}
	for i, tool := range body.Tools {
		addresses[toolsContainer(i)] = tool.URL
		containers = append(containers, toolsContainer(i))
	}
	policies := make([]*unstructured.Unstructured, 0, len(containers))
	for _, container := range containers {
		host, err := gatewayHostOf(addresses[container])
		if err != nil {
			return nil, err
		}
		spec := map[string]any{"hosts": []any{host}, "connections": []any{
			map[string]any{"name": connectionOf(container), "hosts": []any{host}},
		}}
		policy := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": egressPolicies.GroupVersion().String(), "kind": "EgressPolicy", "spec": spec,
		}}
		policy.SetName(policyOf(name, container))
		policy.SetNamespace(p.cfg.Namespace)
		policy.SetLabels(labelsOf(name))
		policies = append(policies, policy)
	}

	return policies, nil
}
