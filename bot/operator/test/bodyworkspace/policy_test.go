package bodyworkspace_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

var dryRun = metav1.CreateOptions{DryRun: []string{metav1.DryRunAll}}

// smallPod is a Pod that restricted admits, and no body's.
func smallPod(name string) *corev1.Pod {
	return &corev1.Pod{Name: name, Spec: corev1.PodSpec{
		SecurityContext: &corev1.PodSecurityContext{
			RunAsNonRoot: ptr.To(true), RunAsUser: ptr.To(int64(1000)),
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		Containers: []corev1.Container{smallContainer("small")},
	}}
}

func smallContainer(name string) corev1.Container {
	return corev1.Container{Name: name, Image: bodyImage, SecurityContext: &corev1.SecurityContext{
		RunAsUser: ptr.To(int64(1000)), AllowPrivilegeEscalation: ptr.To(false),
		Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}}
}

func containerOf(pod *corev1.Pod, name string) *corev1.Container {
	return &pod.Spec.Containers[slices.IndexFunc(pod.Spec.Containers,
		func(c corev1.Container) bool { return c.Name == name })]
}

func volumeOf(pod *corev1.Pod, name string) *corev1.Volume {
	return &pod.Spec.Volumes[slices.IndexFunc(pod.Spec.Volumes, func(v corev1.Volume) bool { return v.Name == name })]
}

func mountOf(pod *corev1.Pod, container, volume string) *corev1.VolumeMount {
	c := containerOf(pod, container)

	return &c.VolumeMounts[slices.IndexFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == volume })]
}

// holdOf is the mount of the folder that says which conversation is open.
func holdOf(pod *corev1.Pod, container string) *corev1.VolumeMount {
	c := containerOf(pod, container)

	hold := func(m corev1.VolumeMount) bool { return m.SubPath == "hold" }

	return &c.VolumeMounts[slices.IndexFunc(c.VolumeMounts, hold)]
}

// Names that no body has, and how a case reads whose dry run was let through.
const (
	other          = "other"
	defaultAccount = "default"
	letThrough     = "was let through"
)

// The messages of the policy that more than one case is refused with.
const (
	anotherField     = "a body's Pod sets a field it has no use for"
	containerField   = "a container of a body sets a field it has no use for"
	anotherMount     = "a container of a body has another mount"
	anotherVariable  = "a container of a body has a variable it is not to have"
	anotherCommand   = "a container of a body runs another command"
	anotherVolume    = "a body's Pod has another volume"
	anotherDoor      = "a door is not a read-only volume of the gateway's driver with the name of a policy alone"
	anothersPolicy   = "a door names the policy of another route, container or body"
	anotherContainer = "a body's Pod has the containers core, launcher, adapter, brain, computer, answers and one for " +
		"each tool server"
	anotherName = "the name is not one of a body's"
	anotherAct  = "the connector does not do this here"
)

func TestThePolicyTakesABodysPodAndRefusesEachOther(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	body := p.body(t)
	require.NoError(t, p.admin.CoreV1().Pods(p.bodies).Delete(t.Context(), body.Name,
		metav1.DeleteOptions{GracePeriodSeconds: ptr.To(int64(0))}))
	create := func(t *testing.T, pod *corev1.Pod) error {
		t.Helper()
		return errOf(p.connector.CoreV1().Pods(p.bodies).Create(t.Context(), pod, dryRun))
	}
	secretEnv := corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		Name: firstKey, Key: "key"}}
	secret := corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: firstKey}}
	runs := &corev1.ExecAction{Command: []string{"/bin/true"}}

	for name, tc := range map[string]struct {
		change  func(*corev1.Pod)
		message string
	}{
		"another command": {func(b *corev1.Pod) { containerOf(b, "brain").Command = []string{"/bin/sh"} }, anotherCommand},
		"a command with one more argument": {func(b *corev1.Pod) {
			c := containerOf(b, "computer")
			c.Command = append(c.Command, "--key=model=/run/adam/keys/model")
		}, anotherCommand},
		"no command": {func(b *corev1.Pod) { containerOf(b, "core").Command = nil }, anotherCommand},
		"another image": {func(b *corev1.Pod) { containerOf(b, "brain").Image = strings.Replace(bodyImage, "0", "2", 1) },
			"a container of a body runs another image"},
		"another mount": {func(b *corev1.Pod) { mountOf(b, "brain", "brain-tmp").MountPath = "/elsewhere" }, anotherMount},
		"the core may write which conversation is open": {func(b *corev1.Pod) {
			holdOf(b, "core").ReadOnly = false
		}, anotherMount},
		"the launcher may write which conversation is open": {func(b *corev1.Pod) {
			holdOf(b, "launcher").ReadOnly = false
		}, anotherMount},
		"the core has the whole volume": {func(b *corev1.Pod) {
			hold := holdOf(b, "core")
			hold.SubPath, hold.MountPath, hold.ReadOnly = "", "/body", false
		}, anotherMount},
		"another folder of the volume in the launcher": {func(b *corev1.Pod) {
			holdOf(b, "launcher").SubPath = "conversations"
		}, anotherMount},
		"the volume in the brain": {func(b *corev1.Pod) {
			c := containerOf(b, "brain")
			c.VolumeMounts = append(c.VolumeMounts, *holdOf(b, "core"))
		}, anotherMount},
		"the key in the part for the host": {func(b *corev1.Pod) {
			c := containerOf(b, "answers")
			c.VolumeMounts = append(c.VolumeMounts, *mountOf(b, "brain", "brain-key"))
		}, anotherMount},
		"a gateway told to the part for the host": {func(b *corev1.Pod) {
			c := containerOf(b, "answers")
			c.Command = append(c.Command, "--gateway=/run/sandbox/gateway/gateway.sock")
		}, anotherCommand},
		"args": {func(b *corev1.Pod) { containerOf(b, "core").Args = []string{"--more"} }, containerField},
		"an exec probe": {func(b *corev1.Pod) {
			containerOf(b, "brain").LivenessProbe = &corev1.Probe{Exec: runs}
		}, containerField},
		"postStart": {func(b *corev1.Pod) {
			containerOf(b, "brain").Lifecycle = &corev1.Lifecycle{PostStart: &corev1.LifecycleHandler{Exec: runs}}
		}, containerField},
		"a message of its end from another file": {func(b *corev1.Pod) {
			containerOf(b, "brain").TerminationMessagePath = "/run/adam/keys/model"
		},
			"a container of a body reports its end from another place"},
		"a message of its end from the log": {func(b *corev1.Pod) {
			containerOf(b, "brain").TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
		}, "a container of a body reports its end from another place"},
		"a variable of a plugin": {func(b *corev1.Pod) {
			containerOf(b, "brain").Env = []corev1.EnvVar{{Name: "LD_PRELOAD", Value: "/tmp/x"}}
		}, anotherVariable},
		"a Secret by env": {func(b *corev1.Pod) {
			containerOf(b, "adapter").Env = []corev1.EnvVar{{Name: "ADAM_SPEC", ValueFrom: &secretEnv}}
		}, anotherVariable},
		"a Secret by envFrom": {func(b *corev1.Pod) {
			containerOf(b, "adapter").EnvFrom = []corev1.EnvFromSource{
				{SecretRef: &corev1.SecretEnvSource{Name: firstKey}}}
		}, containerField},
		"a Secret by a projected volume": {func(b *corev1.Pod) {
			volumeOf(b, "computer-tmp").VolumeSource = corev1.VolumeSource{
				Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
					{Secret: &corev1.SecretProjection{Name: firstKey}}}}}
		}, anotherVolume},
		"a Secret by nodePublishSecretRef": {func(b *corev1.Pod) {
			volumeOf(b, "computer-gateway").CSI.NodePublishSecretRef = &corev1.LocalObjectReference{Name: firstKey}
		}, anotherDoor},
		"a second Secret": {func(b *corev1.Pod) {
			b.Spec.Volumes = append(b.Spec.Volumes, corev1.Volume{Name: "second", VolumeSource: secret})
		}, anotherVolume},
		"a second Secret in place of a folder": {func(b *corev1.Pod) { volumeOf(b, "computer-tmp").VolumeSource = secret },
			anotherVolume},
		"the Secret in another container": {func(b *corev1.Pod) {
			c := containerOf(b, "computer")
			c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "brain-key", MountPath: "/keys", ReadOnly: true})
		}, anotherMount},
		"a Secret of no route": {func(b *corev1.Pod) { volumeOf(b, "brain-key").Secret.SecretName = other },
			"the key is not that of a model route"},
		"an init container": {func(b *corev1.Pod) { b.Spec.InitContainers = []corev1.Container{smallContainer("init")} },
			anotherField},
		"one container more": {func(b *corev1.Pod) {
			b.Spec.Containers = append(b.Spec.Containers,
				smallContainer("more"))
		}, anotherContainer},
		"a shared process namespace": {func(b *corev1.Pod) { b.Spec.ShareProcessNamespace = ptr.To(true) },
			"the containers of a body's Pod share no process namespace"},
		"the node's user namespace": {func(b *corev1.Pod) { b.Spec.HostUsers = nil },
			"a body's Pod has a user namespace of its own"},
		"a token mounted": {func(b *corev1.Pod) { b.Spec.AutomountServiceAccountToken = ptr.To(true) },
			"a body's Pod mounts no token of a ServiceAccount"},
		"a token mounted by saying nothing": {func(b *corev1.Pod) { b.Spec.AutomountServiceAccountToken = nil },
			"a body's Pod mounts no token of a ServiceAccount"},
		"a token by a projected volume": {func(b *corev1.Pod) {
			volumeOf(b, "computer-tmp").VolumeSource = corev1.VolumeSource{
				Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
					{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}}}}}
		}, anotherVolume},
		"the body's folder in a plugin": {func(b *corev1.Pod) {
			c := containerOf(b, "computer")
			c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: "body", MountPath: "/body"})
		}, anotherMount},
		"another body's folder": {func(b *corev1.Pod) {
			volumeOf(b, "body").PersistentVolumeClaim.ClaimName = prefix + strings.Repeat("2", 40)
		},
			"a body's Pod has the folder of another body"},
		"a CSI volume of another driver": {func(b *corev1.Pod) {
			volumeOf(b, "computer-gateway").CSI.Driver = "other.example"
		}, anotherDoor},
		"a CSI volume with another attribute": {func(b *corev1.Pod) {
			volumeOf(b, "computer-gateway").CSI.VolumeAttributes["namespace"] = other
		}, anotherDoor},
		"a CSI volume to write in": {func(b *corev1.Pod) { volumeOf(b, "computer-gateway").CSI.ReadOnly = nil }, anotherDoor},
		"a socket two containers mount": {func(b *corev1.Pod) {
			mountOf(b, "computer", "computer-gateway").Name = "brain-gateway"
		}, anotherMount},
		"a socket by subPath": {func(b *corev1.Pod) { mountOf(b, "computer", "computer-gateway").SubPath = "gateway.sock" },
			anotherMount},
		"a mount that is passed on": {func(b *corev1.Pod) {
			mountOf(b, "computer", "computer-tmp").MountPropagation = ptr.To(corev1.MountPropagationHostToContainer)
		}, anotherMount},
		"another container's policy": {func(b *corev1.Pod) {
			volumeOf(b, "tools-0-gateway").CSI.VolumeAttributes["egressPolicy"] = string(workspace) + ".computer"
		}, anothersPolicy},
		"another body's policy": {func(b *corev1.Pod) {
			volumeOf(b, "computer-gateway").CSI.VolumeAttributes["egressPolicy"] = prefix + strings.Repeat("2", 40) + ".computer"
		}, anothersPolicy},
		"the route's policy in the adapter": {func(b *corev1.Pod) {
			volumeOf(b, "adapter-gateway").CSI.VolumeAttributes["egressPolicy"] = "model-first"
		}, anothersPolicy},
		"the brain behind a policy the connector made": {func(b *corev1.Pod) {
			volumeOf(b, "brain-gateway").CSI.VolumeAttributes["egressPolicy"] = string(workspace) + ".computer"
		}, anothersPolicy},
		"a Secret and a socket of two routes": {func(b *corev1.Pod) {
			volumeOf(b, "brain-key").Secret.SecretName = secondKey
		}, anothersPolicy},
		"one user for two plugins": {func(b *corev1.Pod) {
			containerOf(b, "computer").SecurityContext.RunAsUser = containerOf(b, "brain").SecurityContext.RunAsUser
		}, "a container of a body runs as another user"},
		"our user for a plugin": {func(b *corev1.Pod) {
			containerOf(b, "brain").SecurityContext.RunAsUser = ptr.To(
				int64(65532))
		},
			"a container of a body runs as another user"},
		"another security context": {func(b *corev1.Pod) {
			containerOf(b, "brain").SecurityContext.RunAsNonRoot = ptr.To(true)
		},
			"a container of a body has another security context"},
		"another ServiceAccount": {func(b *corev1.Pod) { b.Spec.ServiceAccountName = defaultAccount },
			fmt.Sprintf("a body's Pod runs as the ServiceAccount of its own name (policy %s)", p.hash)},
		"another annotation": {func(b *corev1.Pod) { b.Annotations["example/more"] = "a word" },
			"a body's Pod has the annotation of its form alone"},
		"a node it names itself": {func(b *corev1.Pod) { b.Spec.NodeName = "node-1" }, anotherField},
		"another name":           {func(b *corev1.Pod) { b.Name = other }, anotherName},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, create(t, body.DeepCopy()), "the control: the body's own Pod is taken")
			changed := body.DeepCopy()
			tc.change(changed)
			p.refusedByPolicy(t, create(t, changed), tc.message)
		})
	}
	t.Run("the other route's Secret with its own socket", func(t *testing.T) {
		second := body.DeepCopy()
		volumeOf(second, "brain-key").Secret.SecretName = secondKey
		volumeOf(second, "brain-gateway").CSI.VolumeAttributes["egressPolicy"] = "model-second"
		require.NoError(t, create(t, second))
	})
	t.Run("another's Pod is no matter of the policy", func(t *testing.T) {
		require.NoError(t, errOf(p.admin.CoreV1().Pods(p.bodies).Create(t.Context(), smallPod(other), dryRun)))
	})
}

func TestThePolicyHoldsWhatIsBesideThePod(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	ctx := t.Context()
	identity := bodyworkspace.IdentityOf(workspace)
	open := func(pod, subresource string, options *corev1.PodExecOptions) error {
		return p.connector.CoreV1().RESTClient().Post().Resource("pods").Namespace(p.bodies).Name(pod).SubResource(
			subresource).
			VersionedParams(options, scheme.ParameterCodec).Do(ctx).Error()
	}

	t.Run("exec", func(t *testing.T) {
		command := []string{"true"}
		run := func(container string) error {
			return open(string(workspace), "exec", &corev1.PodExecOptions{Container: container, Command: command,
				Stdout: true})
		}
		const message = "a program is run in the container adapter alone, named in the request"
		for _, container := range []string{"brain", "core", ""} {
			p.refusedByPolicy(t, run(container), message)
		}
		// The control: the API server lets the adapter's through and then finds no node.
		require.ErrorContains(t, run("adapter"), "does not have a host assigned")
		_, err := p.admin.CoreV1().Pods(p.bodies).Create(ctx, smallPod(other), metav1.CreateOptions{})
		require.NoError(t, err)
		p.refusedByPolicy(t, open(other, "exec", &corev1.PodExecOptions{Container: "adapter", Command: command,
			Stdout: true}), anotherName)
	})

	t.Run("the provider's own way into the adapter", func(t *testing.T) {
		pod, err := p.admin.CoreV1().Pods(p.bodies).Get(ctx, string(workspace), metav1.GetOptions{})
		require.NoError(t, err)
		pod.Status.Phase = corev1.PodRunning
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		_, err = p.admin.CoreV1().Pods(p.bodies).UpdateStatus(ctx, pod, metav1.UpdateOptions{})
		require.NoError(t, err)
		// Neither a right nor the policy refuses it. There is no node to run it at.
		const noNode = "does not have a host assigned"
		require.ErrorContains(t, p.WriteFile(ctx, workspace, "/run/garam-bot/agent/token", []byte("x")), noNode)
		require.ErrorContains(t, errOf(p.Dial(ctx, workspace, 7700)), noNode)
	})

	t.Run("egress policies", func(t *testing.T) {
		held := p.connectorDynamic.Resource(egressPolicies).Namespace(p.bodies)
		policy := func(name string, spec map[string]any) *unstructured.Unstructured {
			u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "sandbox.garam.sh/v1alpha1",
				"kind": "EgressPolicy", "spec": spec}}
			u.SetName(name)
			return u
		}
		open := map[string]any{"hosts": []any{"elsewhere.example"}}
		p.refusedByPolicy(t, errOf(held.Create(ctx, policy("model-first", open), dryRun)), anotherName)
		route, err := p.adminDynamic.Resource(egressPolicies).Namespace(p.bodies).Create(ctx, policy("model-first", open),
			metav1.CreateOptions{})
		require.NoError(t, err)
		route.Object["spec"] = map[string]any{"hosts": []any{"other.example"}}
		p.refusedByPolicy(t, errOf(held.Update(ctx, route, metav1.UpdateOptions{})), anotherName)
		p.refusedByPolicy(t, held.Delete(ctx, "model-first", metav1.DeleteOptions{}), anotherName)
		p.refusedByPolicy(t, errOf(held.Create(ctx, policy(string(workspace)+".brain", open), dryRun)), anotherName)

		own, err := held.Get(ctx, string(workspace)+".computer", metav1.GetOptions{})
		require.NoError(t, err)
		own.Object["spec"] = open
		require.NoError(t, errOf(held.Update(ctx, own, metav1.UpdateOptions{DryRun: dryRun.DryRun})), "the control")
		for _, spec := range []map[string]any{{"internet": true}, {"routes": []any{firstRoute}}} {
			own.Object["spec"] = spec
			p.refusedByPolicy(t, errOf(held.Update(ctx, own, metav1.UpdateOptions{})),
				"a body's policy opens no model route and no internet")
		}
	})

	t.Run("volume claims and ServiceAccounts", func(t *testing.T) {
		claims, accounts := p.connector.CoreV1().PersistentVolumeClaims(p.bodies),
			p.connector.CoreV1().ServiceAccounts(p.bodies)
		claim := func() *corev1.PersistentVolumeClaim {
			return &corev1.PersistentVolumeClaim{
				Name: prefix + strings.Repeat("2", 40),
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}},
				},
			}
		}
		require.NoError(t, errOf(claims.Create(ctx, claim(), dryRun)), "the control")
		const message = "a body's volume claim names no volume and no source"
		copied := claim()
		copied.Spec.DataSource = &corev1.TypedLocalObjectReference{Kind: "PersistentVolumeClaim", Name: string(workspace)}
		p.refusedByPolicy(t, errOf(claims.Create(ctx, copied, dryRun)), message)
		bound := claim()
		bound.Spec.VolumeName = "another"
		p.refusedByPolicy(t, errOf(claims.Create(ctx, bound, dryRun)), message)

		account := &corev1.ServiceAccount{Name: "body." + prefix + strings.Repeat("2", 40)}
		require.NoError(t, errOf(accounts.Create(ctx, account, dryRun)), "the control")
		account.Annotations = map[string]string{"cloud.example/role": "admin"}
		p.refusedByPolicy(t, errOf(accounts.Create(ctx, account, dryRun)),
			"a body's ServiceAccount has a name and labels alone")
	})

	t.Run("tokens", func(t *testing.T) {
		_, err := p.admin.CoreV1().ServiceAccounts(p.bodies).Create(ctx,
			&corev1.ServiceAccount{Name: defaultAccount}, metav1.CreateOptions{})
		require.NoError(t, err)
		token := func(account string, seconds int64, audiences ...string) error {
			return errOf(p.connector.CoreV1().ServiceAccounts(p.bodies).CreateToken(ctx, account, &authenticationv1.TokenRequest{
				Spec: authenticationv1.TokenRequestSpec{Audiences: audiences, ExpirationSeconds: &seconds}},
				metav1.CreateOptions{}))
		}
		require.NoError(t, token(identity, 600, audience), "the control")
		const message = "a body's token is for the node API alone and for 10 minutes at most"
		p.refusedByPolicy(t, token(defaultAccount, 600, audience), anotherName)
		p.refusedByPolicy(t, token(identity, 600, other), message)
		p.refusedByPolicy(t, token(identity, 600, audience, other), message)
		p.refusedByPolicy(t, token(identity, 600), message)
		p.refusedByPolicy(t, token(identity, 601, audience), message)
	})

	t.Run("Roles and RoleBindings", func(t *testing.T) {
		roles, bindings := p.connector.RbacV1().Roles(p.sandboxes), p.connector.RbacV1().RoleBindings(p.sandboxes)
		role, err := roles.Get(ctx, identity, metav1.GetOptions{})
		require.NoError(t, err)
		binding, err := bindings.Get(ctx, identity, metav1.GetOptions{})
		require.NoError(t, err)
		const other = prefix + "2222222222222222222222222222222222222222"
		newRole := func(change func(*rbacv1.Role)) error {
			next := &rbacv1.Role{Name: "body." + other, Rules: role.DeepCopy().Rules}
			for i := range next.Rules {
				next.Rules[i].ResourceNames = []string{other}
			}
			change(next)
			return errOf(roles.Create(ctx, next, dryRun))
		}
		require.NoError(t, newRole(func(*rbacv1.Role) {}), "the control")
		const message = "a body's Role lets it run programs in its one computer and use its files"
		p.refusedByPolicy(t, newRole(func(r *rbacv1.Role) { r.Rules[0].ResourceNames = nil }), message)
		p.refusedByPolicy(t, newRole(func(r *rbacv1.Role) { r.Rules[0].ResourceNames = []string{string(workspace)} }),
			message)
		p.refusedByPolicy(t, newRole(func(r *rbacv1.Role) { r.Name = other }), anotherName)

		newBinding := func(change func(*rbacv1.RoleBinding)) error {
			next := &rbacv1.RoleBinding{Name: identity, RoleRef: binding.RoleRef,
				Subjects: slices.Clone(binding.Subjects)}
			change(next)
			return errOf(bindings.Create(ctx, next, dryRun))
		}
		require.NoError(t, p.admin.RbacV1().RoleBindings(p.sandboxes).Delete(ctx, identity, metav1.DeleteOptions{}))
		require.NoError(t, newBinding(func(*rbacv1.RoleBinding) {}), "the control")
		// The connector may bind these as far as its rights go, so it is the policy that refuses.
		_, err = p.admin.RbacV1().ClusterRoles().Create(ctx,
			&rbacv1.ClusterRole{Name: identity}, metav1.CreateOptions{})
		require.NoError(t, err)
		_, err = p.admin.RbacV1().Roles(p.sandboxes).Create(ctx, &rbacv1.Role{Name: other},
			metav1.CreateOptions{})
		require.NoError(t, err)
		const bound = "a body's RoleBinding gives the Role of its name to the ServiceAccount of its name"
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) { b.RoleRef.Kind = "ClusterRole" }), bound)
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) { b.RoleRef.Name = other }), bound)
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) { b.Subjects[0].Name = defaultAccount }), bound)
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) { b.Subjects[0].Namespace = p.sandboxes }), bound)
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) {
			b.Subjects = append(b.Subjects, b.Subjects[0])
		}), bound)
		p.refusedByPolicy(t, newBinding(func(b *rbacv1.RoleBinding) {
			b.Subjects = []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: identity}}
		}), bound)
		p.refusedByPolicy(t, roles.Delete(ctx, other, metav1.DeleteOptions{}), anotherName)
	})

	t.Run("deletes of names that are not a body's", func(t *testing.T) {
		pods := p.connector.CoreV1().Pods(p.bodies)
		p.refusedByPolicy(t, pods.Delete(ctx, other, metav1.DeleteOptions{}), anotherName)
		p.refusedByPolicy(t, p.connector.CoreV1().ServiceAccounts(p.bodies).Delete(ctx, defaultAccount,
			metav1.DeleteOptions{}),
			anotherName)
		require.NoError(t, pods.Delete(ctx, string(workspace), metav1.DeleteOptions{}), "the control")
	})
}

// TestRightsAloneRefuseTheRest asks for what the connector has no right to, and then, with the right given
// by mistake, finds the policy behind it.
func TestRightsAloneRefuseTheRest(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	ctx, pod := t.Context(), string(workspace)
	template := corev1.PodTemplateSpec{Labels: map[string]string{"a": "b"},
		Spec: smallPod("").Spec}
	selector := &metav1.LabelSelector{MatchLabels: template.Labels}
	job := template
	job.Spec.RestartPolicy = corev1.RestartPolicyNever
	meta := metav1.ObjectMeta{Name: pod}
	connect := func(what string) func() error {
		return func() error {
			return p.connector.CoreV1().RESTClient().Post().Resource("pods").Namespace(p.bodies).Name(pod).SubResource(
				what).Do(ctx).Error()
		}
	}
	acts := map[string]struct {
		rule rbacv1.PolicyRule
		act  func() error
	}{
		"attach":       {rule("", "pods/attach", verbCreate), connect("attach")},
		"port-forward": {rule("", "pods/portforward", verbCreate), connect("portforward")},
		"an ephemeral container": {rule("", "pods/ephemeralcontainers", "get", "update", "patch"), func() error {
			held, err := p.admin.CoreV1().Pods(p.bodies).Get(ctx, pod, metav1.GetOptions{})
			require.NoError(t, err)
			small := smallContainer("debug")
			held.Spec.EphemeralContainers = []corev1.EphemeralContainer{
				{Name: small.Name, Image: small.Image, SecurityContext: small.SecurityContext}}
			return errOf(p.connector.CoreV1().Pods(p.bodies).UpdateEphemeralContainers(ctx, pod, held, metav1.UpdateOptions{}))
		}},
		"a patch of a Pod that is there": {rule("", "pods", "patch"), func() error {
			return errOf(p.connector.CoreV1().Pods(p.bodies).Patch(ctx, pod, types.StrategicMergePatchType,
				[]byte(`{"spec":{"containers":[{"name":"brain","image":"registry.example/other:1"}]}}`), metav1.PatchOptions{}))
		}},
		"a Secret": {rule("", "secrets", verbCreate), func() error {
			return errOf(p.connector.CoreV1().Secrets(p.bodies).Create(ctx, &corev1.Secret{ObjectMeta: meta}, dryRun))
		}},
		"a network policy": {rule("networking.k8s.io", "networkpolicies", verbCreate), func() error {
			return errOf(p.connector.NetworkingV1().NetworkPolicies(p.bodies).Create(ctx,
				&networkingv1.NetworkPolicy{ObjectMeta: meta}, dryRun))
		}},
		"a Deployment": {rule("apps", "deployments", verbCreate), func() error {
			return errOf(p.connector.AppsV1().Deployments(p.bodies).Create(ctx, &appsv1.Deployment{
				ObjectMeta: meta, Spec: appsv1.DeploymentSpec{Selector: selector, Template: template}}, dryRun))
		}},
		"a StatefulSet": {rule("apps", "statefulsets", verbCreate), func() error {
			return errOf(p.connector.AppsV1().StatefulSets(p.bodies).Create(ctx, &appsv1.StatefulSet{
				ObjectMeta: meta, Spec: appsv1.StatefulSetSpec{Selector: selector, Template: template}}, dryRun))
		}},
		"a Job": {rule("batch", "jobs", verbCreate), func() error {
			return errOf(p.connector.BatchV1().Jobs(p.bodies).Create(ctx,
				&batchv1.Job{ObjectMeta: meta, Spec: batchv1.JobSpec{Template: job}}, dryRun))
		}},
	}
	for name, tc := range acts {
		t.Run(name, func(t *testing.T) {
			refusedByRights(t, tc.act())
			p.grant(t, p.bodies, p.connectorName, tc.rule)
			var err error
			require.Eventually(t, func() bool {
				err = tc.act()
				return err == nil || !strings.Contains(err.Error(), "cannot ")
			}, takesHold, 50*time.Millisecond)
			p.refusedByPolicy(t, err, anotherAct)
		})
	}
	// This API server has no Sandboxes, so the right is all there is to ask about.
	t.Run("a Sandbox", func(t *testing.T) {
		sandboxes := schema.GroupVersionResource{Group: sandboxGroup, Version: "v1beta1", Resource: "sandboxes"}
		refusedByRights(t, errOf(p.connectorDynamic.Resource(sandboxes).Namespace(p.bodies).Create(ctx,
			&unstructured.Unstructured{Object: map[string]any{"apiVersion": "agents.x-k8s.io/v1beta1", "kind": "Sandbox",
				"metadata": map[string]any{"name": pod}}}, metav1.CreateOptions{})))
	})
}

func rule(group, resources string, verbs ...string) rbacv1.PolicyRule {
	return rbacv1.PolicyRule{APIGroups: []string{group}, Resources: []string{resources}, Verbs: verbs}
}

// TestNoBodyIsMadeWhereThePolicyIsNotFound puts the cluster into each state in which the dry run is not
// answered by this very policy.
func TestNoBodyIsMadeWhereThePolicyIsNotFound(t *testing.T) {
	t.Parallel()
	passes := func(_ *place, err error) bool { return err == nil }
	for name, tc := range map[string]struct {
		change func(*testing.T, *place)
		// holds says by the answer to a small Pod that the change took hold.
		holds  func(*place, error) bool
		reason string
	}{
		"the binding is gone": {func(t *testing.T, p *place) {
			require.NoError(t, p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings().Delete(t.Context(),
				p.policy, metav1.DeleteOptions{}))
		}, passes, letThrough},
		"the policy is gone": {func(t *testing.T, p *place) {
			require.NoError(t, p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicies().Delete(t.Context(), p.policy,
				metav1.DeleteOptions{}))
		}, passes, letThrough},
		"the binding only audits": {func(t *testing.T, p *place) {
			bindings := p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings()
			held, err := bindings.Get(t.Context(), p.policy, metav1.GetOptions{})
			require.NoError(t, err)
			held.Spec.ValidationActions = []admissionv1.ValidationAction{admissionv1.Audit}
			require.NoError(t, errOf(bindings.Update(t.Context(), held, metav1.UpdateOptions{})))
		}, passes, letThrough},
		"the policy of its name has another text": {func(t *testing.T, p *place) {
			text, _, err := bodyworkspace.RenderPolicy(bodyworkspace.PolicySettings{
				Name: p.policy, Connector: p.connectorName, Bodies: p.bodies, Sandboxes: p.sandboxes, Prefix: prefix,
				Audience: "earlier",
				Image:    bodyImage,
			})
			require.NoError(t, err)
			p.applyPolicy(t, text)
		}, func(p *place, err error) bool {
			return err != nil && strings.Contains(err.Error(), "(policy ") && !strings.Contains(err.Error(), p.hash)
		}, "for another reason"},
		"no policy and a full quota": {func(t *testing.T, p *place) {
			p.fillQuota(t)
			require.NoError(t, p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicies().Delete(t.Context(), p.policy,
				metav1.DeleteOptions{}))
		}, func(_ *place, err error) bool { return err != nil && strings.Contains(err.Error(), "exceeded quota") },
			"exceeded quota"},
		"no policy and a name that is taken": {func(t *testing.T, p *place) {
			require.NoError(t, errOf(p.admin.CoreV1().Pods(p.bodies).Create(t.Context(), smallPod(string(workspace)),
				metav1.CreateOptions{})))
			require.NoError(t, p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicies().Delete(t.Context(), p.policy,
				metav1.DeleteOptions{}))
		}, passes, "already exists"},
		"no right to make Pods": {func(t *testing.T, p *place) {
			require.NoError(t, p.admin.RbacV1().RoleBindings(p.bodies).DeleteCollection(t.Context(), metav1.DeleteOptions{},
				metav1.ListOptions{}))
			p.grant(t, p.bodies, p.connectorName, rule("", "pods", "get"), rule("sandbox.garam.sh", "egresspolicies", "list"))
		}, func(p *place, err error) bool {
			// The new rights take hold after the old ones are gone, and what is under test needs the read.
			_, read := p.connector.CoreV1().Pods(p.bodies).Get(context.Background(), "none", metav1.GetOptions{})
			return err != nil && strings.Contains(err.Error(), "cannot create") && apierrors.IsNotFound(read)
		}, "cannot create resource"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPlace(t) // whose policy was in force, which is the control
			tc.change(t, p)
			p.awaitProbe(t, name, func(err error) bool { return tc.holds(p, err) })
			before, err := p.admin.CoreV1().Pods(p.bodies).List(t.Context(), metav1.ListOptions{})
			require.NoError(t, err)

			ws, _, err := p.Create(t.Context(), workspace, v1alpha1.Spec{
				Image: bodyImage, Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}})
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
			assert.Contains(t, ws.Status.Reason, "the bodies' admission policy was not found")
			assert.Contains(t, p.log.String(), tc.reason)
			after, err := p.admin.CoreV1().Pods(p.bodies).List(t.Context(), metav1.ListOptions{})
			require.NoError(t, err)
			assert.Equal(t, before.Items, after.Items)
			claims, err := p.admin.CoreV1().PersistentVolumeClaims(p.bodies).List(t.Context(), metav1.ListOptions{})
			require.NoError(t, err)
			assert.Empty(t, claims.Items)
		})
	}
}

// TestNoBodyIsMadeAnewOnceThePolicyIsGone takes the policy away while a body runs: the one that runs is
// left, and none is made in its place.
func TestNoBodyIsMadeAnewOnceThePolicyIsGone(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	pods := p.admin.CoreV1().Pods(p.bodies)
	made, err := pods.Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	require.NoError(t, p.admin.AdmissionregistrationV1().ValidatingAdmissionPolicies().Delete(t.Context(), p.policy,
		metav1.DeleteOptions{}))
	p.awaitProbe(t, "the policy is gone", func(err error) bool { return err == nil })
	spec := v1alpha1.Spec{Image: bodyImage,
		Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}}

	_, _, err = p.Create(t.Context(), workspace, spec)
	require.NoError(t, err)
	left, err := pods.Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	assert.Equal(t, made.UID, left.UID)

	// Its Pod gone, as when a node loses it.
	require.NoError(t, pods.Delete(t.Context(), string(workspace), metav1.DeleteOptions{GracePeriodSeconds: new(int64)}))
	ws, _, err := p.Create(t.Context(), workspace, spec)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseUnknown, ws.Status.Phase)
	assert.Contains(t, ws.Status.Reason, "the bodies' admission policy was not found")
	after, err := pods.List(t.Context(), metav1.ListOptions{})
	require.NoError(t, err)
	assert.Empty(t, after.Items)
}

// TestThePolicyIsFoundUnderAFullQuota shows that the quota, which is looked at after the policy, hides
// nothing: the body's own Pod is what it refuses.
func TestThePolicyIsFoundUnderAFullQuota(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.fillQuota(t)
	_, _, err := p.Create(t.Context(), workspace, v1alpha1.Spec{
		Image: bodyImage, Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30}})
	require.ErrorContains(t, err, "create the body of "+string(workspace))
	require.ErrorContains(t, err, "exceeded quota")
}

// TestPodSecurityAnswersBeforeThePolicy shows the one answer a body's own Pod never gets, since it keeps to
// restricted: it names no policy.
func TestPodSecurityAnswersBeforeThePolicy(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	pod := smallPod(string(workspace))
	pod.Spec.Containers[0].SecurityContext.AllowPrivilegeEscalation = ptr.To(true)
	err := errOf(p.connector.CoreV1().Pods(p.bodies).Create(t.Context(), pod, dryRun))
	require.ErrorContains(t, err, "violates PodSecurity")
	require.NotContains(t, err.Error(), "ValidatingAdmissionPolicy")
}

// TestABodyIsMadeWhereTheNamespaceHasALimitRange has the API server write an annotation of its own.
func TestABodyIsMadeWhereTheNamespaceHasALimitRange(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	_, err := p.admin.CoreV1().LimitRanges(p.bodies).Create(t.Context(), &corev1.LimitRange{
		Name: "defaults", Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{
			Type: corev1.LimitTypeContainer, Default: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("2")}}}}},
		metav1.CreateOptions{})
	require.NoError(t, err)
	const written = "kubernetes.io/limit-ranger"
	require.Eventually(t, func() bool {
		pod, err := p.admin.CoreV1().Pods(p.bodies).Create(t.Context(), smallPod(other), dryRun)
		return err == nil && pod.Annotations[written] != ""
	}, takesHold, 50*time.Millisecond)

	assert.Contains(t, p.body(t).Annotations, written)
}

// fillQuota leaves the bodies' namespace no Pod. No controller counts here, so the count is written too.
func (p *place) fillQuota(t *testing.T) {
	t.Helper()
	none := corev1.ResourceList{corev1.ResourcePods: resource.MustParse("0")}
	quotas := p.admin.CoreV1().ResourceQuotas(p.bodies)
	quota, err := quotas.Create(t.Context(), &corev1.ResourceQuota{
		Name: "none", Spec: corev1.ResourceQuotaSpec{Hard: none}}, metav1.CreateOptions{})
	require.NoError(t, err)
	quota.Status = corev1.ResourceQuotaStatus{Hard: none, Used: none}
	_, err = quotas.UpdateStatus(t.Context(), quota, metav1.UpdateOptions{})
	require.NoError(t, err)
	// The administrator is held to the quota too, and not to the policy.
	require.Eventually(t, func() bool {
		_, err := p.admin.CoreV1().Pods(p.bodies).Create(t.Context(), smallPod(other), dryRun)
		return err != nil && strings.Contains(err.Error(), "exceeded quota")
	}, takesHold, 50*time.Millisecond)
}
