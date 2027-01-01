package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"path"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/workload"
)

// The recommended labels every workload object carries: what it is, and which object it was built for.
const (
	labelName     = workload.LabelName
	labelInstance = "app.kubernetes.io/instance"
)

const (
	// botContainerName is the one container of a Bot's Pod, the garam-bot runtime.
	botContainerName = "runtime"

	// botAppName labels every object built for a Bot, and the Pod the Bot's StatefulSet makes, so the
	// Pod maps back to its Bot.
	botAppName = workload.BotApp

	// The runtime's user and group, named by number in its image (garam-bot runtime.md §What the image
	// asks of the Pod). Every file mounted into the Pod is readable by that group.
	botRunAsUser = 65532
	botFSGroup   = 65532

	// The files mounted into the runtime, read-only, and where.
	botFileDir     = "/etc/garam-bot/bot"
	botFileName    = "bot.yaml"
	trustDir       = "/etc/garam-bot/connector"
	credentialDir  = "/var/run/secrets/garam-connector"
	credentialName = "token"
	// workspaceCredentialName is interface 7's credential, beside interface 6's in the same volume.
	workspaceCredentialName = "workspace-token"
	// hostingCredentialName is interface 9's credential, in that volume too.
	hostingCredentialName = "hosting-token"
	botFileVolume         = "bot"
	// botInboxDir is where a Bot with no garam identity is given its tasks, on an emptyDir of its Pod
	// (ADR 0104), and what `garam-bot send` writes to by default.
	botInboxDir      = "/run/garam-bot/inbox"
	botInboxVolume   = "inbox"
	trustVolume      = "connector-trust"
	credentialVolume = "connector-credential"

	// credentialLifetime is the projected ServiceAccount token's expirationSeconds: the life the
	// connector's bound refuses beyond is an hour, and the kubelet replaces it at 80 % (ADR 0097).
	credentialLifetime = 600

	// controllerTrustName is a Bot's controller binding's trust in the trust copy, beside the
	// connector's, and bindingFileName its binding as the runtime reads it, beside the Bot file.
	controllerTrustName = "controller-trust.crt"
	bindingFileName     = "binding.json"

	// annotationBotDigest, on the Pod template, is botDigest, so a change of it replaces the Pod: the
	// runtime reads its files once, at start.
	annotationBotDigest = "bot.garam.sh/bot-digest"

	// botFileMode lets the Pod's group read a mounted file and nobody write it.
	botFileMode = 0o440
)

// botLabels are the labels of every object built for bot, and of its Pod.
func botLabels(bot *botv1.Bot) map[string]string {
	return map[string]string{labelName: botAppName, labelInstance: bot.Name}
}

// botFileConfigMapName and trustCopyName are the ConfigMaps of bot's namespace that hold its Bot file
// and its copy of the connector's trust bundle. Each is the Bot's alone, so each is owned by it.
func botFileConfigMapName(bot *botv1.Bot) string { return bot.Name + "-bot" }
func trustCopyName(bot *botv1.Bot) string        { return bot.Name + "-connector-trust" }

// botFile is the Bot in interface 1's file form, as the runtime reads it with manifest.Parse: the
// kind, the name, namespace and generation the status reports, the ownership marker, whose source a
// Bot of a binding is addressed by at its controller (OWN-2), and the spec. Nothing of the object's
// status or other metadata is written.
func botFile(bot *botv1.Bot) ([]byte, error) {
	metadata := map[string]any{"name": bot.Name, "namespace": bot.Namespace, "generation": bot.Generation}
	if owner, ok := bot.Labels[botv1.LabelManagedBy]; ok {
		metadata["labels"] = map[string]string{botv1.LabelManagedBy: owner}
	}
	annotations := map[string]string{}
	for _, key := range []string{botv1.AnnotationSource, botv1.AnnotationSourceGeneration} {
		if value, ok := bot.Annotations[key]; ok {
			annotations[key] = value
		}
	}
	if len(annotations) > 0 {
		metadata["annotations"] = annotations
	}
	return yaml.Marshal(map[string]any{
		"apiVersion": botv1.GroupVersion.String(),
		"kind":       "Bot",
		"metadata":   metadata,
		"spec":       bot.Spec,
	})
}

const (
	// botEndGrace is how long a Bot's Pod has to end, and botTaskWait how long of it the runtime lets the task
	// in hand go on, which leaves it the time to write its last status (bot ADR 0154).
	botEndGrace = 30 * time.Second
	botTaskWait = 20 * time.Second
)

// botDigest is the digest of what the runtime reads of its Bot file and of binding, its controller
// binding file, nil for none. It leaves out what the connector alone reads from the Bot object, the
// workspaces' start and restart, the bot's stop and the plugins, and the generations, which grow with those.
func botDigest(bot *botv1.Bot, binding []byte) (string, error) {
	read := bot.DeepCopy()
	read.Generation = 0
	delete(read.Annotations, botv1.AnnotationSourceGeneration)
	read.Spec.WorkspaceStart, read.Spec.WorkspaceStop = nil, nil
	read.Spec.WorkspaceRestart, read.Spec.Plugins = nil, nil
	file, err := botFile(read)
	if err != nil {
		return "", err
	}
	// A NUL, which the YAML holds none of, keeps the two files apart.
	sum := sha256.Sum256(append(append(file, 0), binding...))
	return hex.EncodeToString(sum[:]), nil
}

// applyServiceAccount makes account the Bot's ServiceAccount: it holds no rights, and no token of it
// is mounted but the one projected for the connector.
func applyServiceAccount(bot *botv1.Bot, account *corev1.ServiceAccount) {
	account.Labels = botLabels(bot)
	account.AutomountServiceAccountToken = ptr.To(false)
}

// applyStatefulSet makes set the Bot's StatefulSet of one, running the runtime on the Bot file and,
// where connector is set, on the trust copy and interface 7's projected credential, which reach the
// Bot's workspace through the connector, and interface 9's, by which it reports its availability there
// (bot ADR 0143), and where controller is given also on interface 6's, which
// obtains the bot's controller token (ADR 0090 decision 3, ADR 0097, ADR 0099 decision 12), and on its
// controller binding, whose message source the runtime long-polls for its tasks, through the binding's
// proxy where it names one (garam-bot ADR 0043 decision 7, operator ADR 0113). Where connector is set
// and subjects are given, the runtime is also given each subject, which it sends the connector
// (operator ADR 0106). digest is botDigest of those files, which the template carries.
func (r *BotReconciler) applyStatefulSet(bot *botv1.Bot, set *appsv1.StatefulSet, connector bool,
	controller *botController, subjects []toolSubject, digest string,
) {
	labels := botLabels(bot)
	set.Labels = labels
	if set.CreationTimestamp.IsZero() {
		set.Spec.Selector = &metav1.LabelSelector{MatchLabels: labels}
	}
	set.Spec.Replicas = ptr.To[int32](1)
	if bot.Spec.Paused() {
		// Its process ends, and nothing but a later start runs it again (interface 1 PAUSE-1).
		set.Spec.Replicas = ptr.To[int32](0)
	}
	template := &set.Spec.Template
	template.Labels = labels
	metav1.SetMetaDataAnnotation(&template.ObjectMeta, annotationBotDigest, digest)
	if r.Bodies != nil {
		metav1.SetMetaDataAnnotation(&template.ObjectMeta, enginechange.AnnotationEngine, bot.Spec.Agent.Harness)
	} else {
		delete(template.Annotations, enginechange.AnnotationEngine)
	}
	spec := &template.Spec
	spec.ServiceAccountName = bot.Name
	spec.AutomountServiceAccountToken = ptr.To(false)
	workload.RestrictPod(spec, botRunAsUser, botFSGroup)
	spec.Volumes = []corev1.Volume{
		{Name: botFileVolume, VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: botFileConfigMapName(bot)},
			DefaultMode:          ptr.To[int32](botFileMode),
		}}},
	}
	args := []string{
		"run", "--bot-file", path.Join(botFileDir, r.botFileNameOf(bot.Spec.Agent.Harness)),
		"--task-wait", botTaskWait.String(),
	}
	spec.TerminationGracePeriodSeconds = ptr.To(int64(botEndGrace.Seconds()))
	mounts := []corev1.VolumeMount{{Name: botFileVolume, MountPath: botFileDir, ReadOnly: true}}
	if connector {
		spec.Volumes = append(spec.Volumes, r.connectorVolumes(bot, controller != nil)...)
		args = append(args,
			"--connector-url", r.ConnectorURL,
			"--connector-trust-file", path.Join(trustDir, r.TrustKey),
			"--workspace-credential-file", path.Join(credentialDir, workspaceCredentialName),
			"--hosting-url", r.ConnectorURL,
			"--hosting-trust-file", path.Join(trustDir, r.TrustKey),
			"--hosting-credential-file", path.Join(credentialDir, hostingCredentialName))
		if controller != nil {
			args = append(args,
				"--credential-file", path.Join(credentialDir, credentialName),
				"--controller-binding-file", path.Join(botFileDir, bindingFileName))
		}
		mounts = append(mounts,
			corev1.VolumeMount{Name: trustVolume, MountPath: trustDir, ReadOnly: true},
			corev1.VolumeMount{Name: credentialVolume, MountPath: credentialDir, ReadOnly: true})
		if len(subjects) > 0 {
			spec.Volumes = append(spec.Volumes, toolSubjectsVolume(subjects))
			args = append(args, "--tool-subject-dir", toolSubjectDir)
			mounts = append(mounts, corev1.VolumeMount{Name: toolSubjectVolume, MountPath: toolSubjectDir, ReadOnly: true})
		}
	}
	if controller == nil {
		spec.Volumes = append(spec.Volumes, corev1.Volume{
			Name: botInboxVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
		})
		args = append(args, "--inbox-dir", botInboxDir)
		mounts = append(mounts, corev1.VolumeMount{Name: botInboxVolume, MountPath: botInboxDir})
	}
	// Every field the API server would default is named, so a pass that changes nothing sends nothing.
	probe := &corev1.Probe{
		ProbeHandler:   corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{runtimeBinary, "probe"}}},
		TimeoutSeconds: 1, PeriodSeconds: 10, SuccessThreshold: 1, FailureThreshold: 3,
	}
	spec.Containers = []corev1.Container{{
		Name:            botContainerName,
		Image:           r.Image,
		ImagePullPolicy: workload.PullPolicy,
		Args:            args,
		ReadinessProbe:  probe,
		LivenessProbe:   probe.DeepCopy(),
		SecurityContext: workload.ContainerSecurityContext(),
		VolumeMounts:    mounts,
		Env:             proxyEnv(controller),
		// Where the runtime writes a failed start's reason, which the Bot's condition reads.
		TerminationMessagePath:   corev1.TerminationMessagePathDefault,
		TerminationMessagePolicy: corev1.TerminationMessageReadFile,
	}}
}

// proxyEnv is the proxy a Bot's Pod reaches its controller through, where its binding names one, and
// what it reaches directly: the connector's Service and the cluster's own names. The runtime's clients
// of the connector go through no proxy whatever the environment says.
func proxyEnv(controller *botController) []corev1.EnvVar {
	if controller == nil || controller.binding.HTTPSProxy == "" {
		return nil
	}
	return []corev1.EnvVar{
		{Name: "HTTPS_PROXY", Value: controller.binding.HTTPSProxy}, {Name: "NO_PROXY", Value: controller.binding.NoProxy},
	}
}

// connectorVolumes are the trust copy and the ServiceAccount tokens projected for the connector:
// interface 7's and interface 9's for every Bot, and interface 6's for a Bot of a controller binding.
func (r *BotReconciler) connectorVolumes(bot *botv1.Bot, bound bool) []corev1.Volume {
	tokens := []corev1.VolumeProjection{{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{
		Audience: r.WorkspaceAudience, ExpirationSeconds: ptr.To[int64](credentialLifetime), Path: workspaceCredentialName,
	}}, {ServiceAccountToken: &corev1.ServiceAccountTokenProjection{
		Audience: hosting.ClusterAudience, ExpirationSeconds: ptr.To[int64](credentialLifetime), Path: hostingCredentialName,
	}}}
	if bound {
		tokens = append(tokens, corev1.VolumeProjection{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{
			Audience: r.Audience, ExpirationSeconds: ptr.To[int64](credentialLifetime), Path: credentialName,
		}})
	}
	return []corev1.Volume{
		{Name: trustVolume, VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: trustCopyName(bot)},
			DefaultMode:          ptr.To[int32](botFileMode),
		}}},
		{Name: credentialVolume, VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{
			Sources: tokens, DefaultMode: ptr.To[int32](botFileMode),
		}}},
	}
}

// runtimeBinary is the runtime image's entrypoint (garam-bot build/runtime.Dockerfile), which the
// probes run as its probe subcommand.
const runtimeBinary = "/garam-bot"
