package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/go-logr/logr"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"
)

const (
	botRelease         = "garam-system/garam"
	botReleaseNS       = "garam-system"
	botTrustConfigMap  = "garam-connector-trust"
	botTrustBundle     = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"
	botImage           = "example.com/garam/bot/runtime@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	botConnectorURL    = "https://garam-connector.garam-system.svc:8443"
	botConnectorAudien = "garam-connector"
	botWorkspaceAud    = "garam-workspace"
)

var botNamespaces atomic.Int32

// newBotNamespace creates a namespace of its own for one spec, claimed for holder where it is not
// empty, with labels.
func newBotNamespace(holder string, labels map[string]string) string {
	GinkgoHelper()
	name := fmt.Sprintf("bots-%d", botNamespaces.Add(1))
	Expect(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}})).
		To(Succeed())
	if holder != "" {
		claimNamespace(name, holder)
	}
	return name
}

// claimNamespace writes namespace's claim, naming holder, as the connector's release does.
func claimNamespace(namespace, holder string) {
	GinkgoHelper()
	lease := &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Name: ClaimLeaseName, Namespace: namespace}}
	err := createOrUpdate(lease, func() { lease.Spec.HolderIdentity = ptr.To(holder) })
	Expect(err).NotTo(HaveOccurred())
}

func createOrUpdate(object client.Object, apply func()) error {
	key := client.ObjectKeyFromObject(object)
	if err := k8sClient.Get(ctx, key, object); apierrors.IsNotFound(err) {
		apply()
		return k8sClient.Create(ctx, object)
	} else if err != nil {
		return err
	}
	apply()
	return k8sClient.Update(ctx, object)
}

// publishTrust writes the connector's trust bundle into the release namespace.
func publishTrust(bundle string) {
	GinkgoHelper()
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: botReleaseNS}}
	if err := k8sClient.Create(ctx, namespace); err != nil && !apierrors.IsAlreadyExists(err) {
		Expect(err).NotTo(HaveOccurred())
	}
	trust := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: botTrustConfigMap, Namespace: botReleaseNS}}
	err := createOrUpdate(trust, func() { trust.Data = map[string]string{trustKeyForTest: bundle} })
	Expect(err).NotTo(HaveOccurred())
}

const trustKeyForTest = "ca.crt"

func newBotReconciler() *BotReconciler {
	return &BotReconciler{
		Client: k8sClient, Scheme: k8sClient.Scheme(),
		Image: botImage, Release: botRelease,
		TrustNamespace: botReleaseNS, TrustConfigMap: botTrustConfigMap, TrustKey: trustKeyForTest,
		DefaultToolsKey: "default-tools",
		ConnectorURL:    botConnectorURL, Audience: botConnectorAudien, WorkspaceAudience: botWorkspaceAud,
	}
}

const (
	botBinding       = "example"
	botBindingTrust  = "example-trust"
	botControllerCA  = "-----BEGIN CERTIFICATE-----\nMIIC\n-----END CERTIFICATE-----\n"
	botMessageURL    = "https://messages.example.test"
	botMessageOrigin = "https://messages.example.test:443"
	botProxy         = "http://proxy.example:3128"
)

// withBinding gives r the controller binding botBinding, its trust in botBindingTrust, published, and
// read through a cache narrowed as the manager's is.
func withBinding(r *BotReconciler) *BotReconciler {
	GinkgoHelper()
	trust := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: botBindingTrust, Namespace: botReleaseNS}}
	Expect(createOrUpdate(trust, func() { trust.Data = map[string]string{trustKeyForTest: botControllerCA} })).To(Succeed())
	r.Bindings = map[string]*ControllerBinding{botBinding: {
		Name: botBinding, MessageSourceURL: botMessageURL, MessageOrigin: botMessageOrigin,
		Trust: BindingTrust{ConfigMap: botBindingTrust, Key: trustKeyForTest}, Cache: trustCache(botBindingTrust),
	}}
	r.Client = releaseNarrowed{r.Client}
	return r
}

// binding is r's binding botBinding, for a spec to change.
func binding(r *BotReconciler) *ControllerBinding { return r.Bindings[botBinding] }

// releaseNarrowed reads in the release namespace no ConfigMap but the trust bundle, as the manager's
// cache does, so a binding's trust is read through its own cache alone.
type releaseNarrowed struct{ client.Client }

func (c releaseNarrowed) Get(ctx context.Context, key client.ObjectKey, object client.Object, options ...client.GetOption) error {
	if _, ok := object.(*corev1.ConfigMap); ok && key.Namespace == botReleaseNS && key.Name != botTrustConfigMap {
		return apierrors.NewNotFound(corev1.Resource("configmaps"), key.Name)
	}
	return c.Client.Get(ctx, key, object, options...)
}

// trustCache starts a cache under TrustCacheOptions for the ConfigMap name of the release namespace,
// stopped when the spec ends.
func trustCache(name string) cache.Cache {
	GinkgoHelper()
	options := TrustCacheOptions(botReleaseNS, name)
	options.Scheme = k8sClient.Scheme()
	started, err := cache.New(cfg, options)
	Expect(err).NotTo(HaveOccurred())
	running, stop := context.WithCancel(ctx)
	DeferCleanup(stop)
	go func() { _ = started.Start(running) }()
	Expect(started.WaitForCacheSync(running)).To(BeTrue())
	return started
}

// createMira creates the Bot mira in namespace, of the controller binding botBinding as its connector
// applies one.
func createMira(namespace string) *botv1.Bot {
	GinkgoHelper()
	return createBotOwned(namespace, "mira", true)
}

// createBotOwned creates the Bot name in namespace, of the controller binding botBinding where bound
// is set and of the cluster otherwise.
func createBotOwned(namespace, name string, bound bool) *botv1.Bot {
	GinkgoHelper()
	bot := &botv1.Bot{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: botv1.BotSpec{
			Persona: botv1.Persona{Role: "Game Lead"},
			Agent:   botv1.Agent{Harness: "claude-code"},
		},
	}
	if bound {
		Expect(botv1.MarkControlled(bot, botv1.Source{
			Controller: botBinding, Record: "bots/" + name, Generation: 1,
		})).To(Succeed())
	}
	Expect(k8sClient.Create(ctx, bot)).To(Succeed())
	return bot
}

// collectSpans sets the process's tracer provider to one that keeps its spans in memory for the spec.
func collectSpans() *tracetest.InMemoryExporter {
	GinkgoHelper()
	spans := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	DeferCleanup(func() { otel.SetTracerProvider(previous) })
	return spans
}

func reconcileBot(r *BotReconciler, bot *botv1.Bot) {
	GinkgoHelper()
	_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)})
	Expect(err).NotTo(HaveOccurred())
}

func getIn[T client.Object](namespace, name string, object T) T {
	GinkgoHelper()
	Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, object)).To(Succeed())
	return object
}

func absentIn(namespace, name string, object client.Object) bool {
	return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, object))
}

// expectControlledByBot asserts object's controller is bot, so the garbage collector deletes it with
// the Bot. envtest runs no garbage collector, so the reference is what is asserted.
func expectControlledByBot(object client.Object, bot *botv1.Bot) {
	GinkgoHelper()
	owner := metav1.GetControllerOf(object)
	Expect(owner).NotTo(BeNil(), "%T %s has a controller", object, object.GetName())
	Expect(owner.UID).To(Equal(bot.UID))
	Expect(owner.Kind).To(Equal("Bot"))
	Expect(owner.BlockOwnerDeletion).To(Equal(ptr.To(true)))
}

func runningOf(namespace, name string) *metav1.Condition {
	GinkgoHelper()
	bot := getIn(namespace, name, &botv1.Bot{})
	return meta.FindStatusCondition(bot.Status.Conditions, botv1.ConditionRunning)
}

var _ = Describe("Bot Controller", func() {
	BeforeEach(func() { publishTrust(botTrustBundle) })

	It("continues the trace of the request that wrote a Bot's declaration, from the annotation the connector put on it", func() {
		spans := collectSpans()
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		bot.Annotations = map[string]string{
			declaration.AnnotationTraceparent: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		}
		Expect(k8sClient.Update(ctx, bot)).To(Succeed())

		reconcileBot(withBinding(newBotReconciler()), bot)

		var reconciled []tracetest.SpanStub
		for _, span := range spans.GetSpans() {
			if span.Name == "reconcile Bot" {
				reconciled = append(reconciled, span)
			}
		}
		Expect(reconciled).To(HaveLen(1))
		Expect(reconciled[0].SpanContext.TraceID().String()).To(Equal("4bf92f3577b34da6a3ce929d0e0e4736"))
		Expect(reconciled[0].Parent.SpanID().String()).To(Equal("00f067aa0ba902b7"))
	})

	It("starts a trace of its own for a Bot that carries no traceparent", func() {
		spans := collectSpans()
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)

		reconcileBot(withBinding(newBotReconciler()), bot)

		Expect(spans.GetSpans()).NotTo(BeEmpty())
		Expect(spans.GetSpans()[len(spans.GetSpans())-1].Parent.IsValid()).To(BeFalse())
	})

	It("builds the ServiceAccount, Bot file, trust copy and StatefulSet a Bot runs on, each controlled by the Bot", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)

		reconcileBot(withBinding(newBotReconciler()), bot)

		account := getIn(namespace, "mira", &corev1.ServiceAccount{})
		Expect(account.AutomountServiceAccountToken).To(Equal(ptr.To(false)), "the ServiceAccount's token is mounted nowhere")
		expectControlledByBot(account, bot)

		file := getIn(namespace, "mira-bot", &corev1.ConfigMap{})
		expectControlledByBot(file, bot)
		var read map[string]any
		Expect(yaml.Unmarshal([]byte(file.Data["bot.yaml"]), &read)).To(Succeed())
		Expect(read).To(HaveKeyWithValue("apiVersion", "bot.garam.sh/v1alpha1"))
		Expect(read).To(HaveKeyWithValue("kind", "Bot"))
		Expect(read["metadata"]).To(Equal(map[string]any{
			"name": "mira", "namespace": namespace, "generation": float64(1),
			"labels":      map[string]any{"bot.garam.sh/managed-by": botBinding},
			"annotations": map[string]any{"bot.garam.sh/source": "bots/mira", "bot.garam.sh/source-generation": "1"},
		}), "the marker, whose source the runtime addresses the Bot by")
		Expect(read["spec"]).To(HaveKeyWithValue("persona", map[string]any{"role": "Game Lead"}))

		trust := getIn(namespace, "mira-connector-trust", &corev1.ConfigMap{})
		expectControlledByBot(trust, bot)
		Expect(trust.Data).To(Equal(map[string]string{"ca.crt": botTrustBundle, "controller-trust.crt": botControllerCA}))

		set := getIn(namespace, "mira", &appsv1.StatefulSet{})
		expectControlledByBot(set, bot)
		Expect(set.Spec.Replicas).To(Equal(ptr.To[int32](1)))
		spec := set.Spec.Template.Spec
		Expect(spec.ServiceAccountName).To(Equal("mira"))
		Expect(spec.AutomountServiceAccountToken).To(Equal(ptr.To(false)))
		Expect(spec.Containers).To(HaveLen(1))
		container := spec.Containers[0]
		Expect(container.Image).To(Equal(botImage))
		Expect(container.ImagePullPolicy).To(Equal(corev1.PullAlways))
		Expect(container.Args).To(Equal(append(botFileArgs(),
			"--connector-url", botConnectorURL,
			"--connector-trust-file", "/etc/garam-bot/connector/ca.crt",
			"--workspace-credential-file", "/var/run/secrets/garam-connector/workspace-token",
			"--credential-file", "/var/run/secrets/garam-connector/token",
			"--controller-binding-file", "/etc/garam-bot/bot/binding.json",
		)))
		Expect(container.ReadinessProbe.Exec.Command).To(Equal([]string{"/garam-bot", "probe"}))
		Expect(container.LivenessProbe.Exec.Command).To(Equal([]string{"/garam-bot", "probe"}))
		Expect(projectedTokens(spec)).To(Equal([]corev1.ServiceAccountTokenProjection{
			{Audience: botWorkspaceAud, ExpirationSeconds: ptr.To[int64](600), Path: "workspace-token"},
			{Audience: botConnectorAudien, ExpirationSeconds: ptr.To[int64](600), Path: "token"},
		}), "interface 7's credential, and interface 6's for a Bot of a controller binding")
	})

	It("builds a cluster-owned Bot's Pod with the trust copy and the workspace credential, and no controller credential", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createBotOwned(namespace, "local", false)

		reconcileBot(withBinding(newBotReconciler()), bot)

		set := getIn(namespace, "local", &appsv1.StatefulSet{})
		Expect(set.Spec.Template.Spec.Containers[0].Args).To(Equal(append(botFileArgs(),
			"--connector-url", botConnectorURL,
			"--connector-trust-file", "/etc/garam-bot/connector/ca.crt",
			"--workspace-credential-file", "/var/run/secrets/garam-connector/workspace-token",
			"--inbox-dir", "/run/garam-bot/inbox",
		)), "no --credential-file: it has no controller, and it takes its tasks from its inbox")
		Expect(set.Spec.Template.Spec.Volumes).To(ContainElement(corev1.Volume{
			Name: "inbox", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
		}))
		Expect(set.Spec.Template.Spec.Containers[0].VolumeMounts).To(ContainElement(
			corev1.VolumeMount{Name: "inbox", MountPath: "/run/garam-bot/inbox"}), "writable, for `garam-bot send`")
		Expect(projectedTokens(set.Spec.Template.Spec)).To(Equal([]corev1.ServiceAccountTokenProjection{
			{Audience: botWorkspaceAud, ExpirationSeconds: ptr.To[int64](600), Path: "workspace-token"},
		}), "no token of interface 6's audience is projected")
		Expect(getIn(namespace, "local-connector-trust", &corev1.ConfigMap{}).Data).To(Equal(map[string]string{"ca.crt": botTrustBundle}))
	})

	It("builds a Bot's Pod that reaches no connector, and waits for no trust, where the manager has none", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		r.ConnectorURL, r.TrustConfigMap = "", "unpublished"

		reconcileBot(r, bot)

		set := getIn(namespace, "mira", &appsv1.StatefulSet{})
		Expect(set.Spec.Template.Spec.Containers[0].Args).To(Equal(append(botFileArgs(), "--inbox-dir", "/run/garam-bot/inbox")))
		Expect(set.Spec.Template.Spec.Volumes).To(HaveLen(2), "the Bot file and the inbox alone")
		Expect(absentIn(namespace, "mira-connector-trust", &corev1.ConfigMap{})).To(BeTrue())
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting), "it waits for no connector's trust")
	})

	It("gives a Bot of a controller binding the binding's file, its trust beside the connector's, and no proxy where the binding names none", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())

		reconcileBot(r, bot)

		var file struct {
			Name, MessageSourceURL, MessageOrigin, TrustFile string
		}
		data := getIn(namespace, "mira-bot", &corev1.ConfigMap{}).Data["binding.json"]
		Expect(json.Unmarshal([]byte(data), &file)).To(Succeed())
		Expect(file.Name).To(Equal(botBinding))
		Expect(file.MessageSourceURL).To(Equal(botMessageURL))
		Expect(file.MessageOrigin).To(Equal(botMessageOrigin))
		Expect(file.TrustFile).To(Equal("/etc/garam-bot/connector/controller-trust.crt"))
		Expect(strings.Count(data, `":`)).To(Equal(4), "the four members alone")
		container := getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template.Spec.Containers[0]
		Expect(container.Args).To(ContainElements("--controller-binding-file", "/etc/garam-bot/bot/binding.json"))
		Expect(container.Args).NotTo(ContainElement("--inbox-dir"), "its tasks are its controller's")
		Expect(container.Env).To(BeEmpty(), "it dials its controller directly")
	})

	It("gives a Bot of a controller binding's Pod the binding's proxy, and the connector and the cluster's names beside it", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		binding(r).HTTPSProxy = botProxy
		binding(r).NoProxy = "garam-connector.garam-system.svc,.svc,.cluster.local,localhost,127.0.0.1"

		reconcileBot(r, bot)

		container := getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template.Spec.Containers[0]
		Expect(container.Env).To(Equal([]corev1.EnvVar{
			{Name: "HTTPS_PROXY", Value: botProxy},
			{Name: "NO_PROXY", Value: "garam-connector.garam-system.svc,.svc,.cluster.local,localhost,127.0.0.1"},
		}))
	})

	It("gives a cluster-owned Bot no controller binding, trust or proxy", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createBotOwned(namespace, "local", false)
		r := withBinding(newBotReconciler())
		binding(r).HTTPSProxy = botProxy

		reconcileBot(r, bot)

		container := getIn(namespace, "local", &appsv1.StatefulSet{}).Spec.Template.Spec.Containers[0]
		Expect(container.Args).NotTo(ContainElement("--controller-binding-file"))
		Expect(container.Args).To(ContainElements("--inbox-dir", "/run/garam-bot/inbox"), "its tasks are its inbox's")
		Expect(container.Env).To(BeEmpty())
		Expect(getIn(namespace, "local-connector-trust", &corev1.ConfigMap{}).Data).To(Equal(map[string]string{trustKeyForTest: botTrustBundle}))
		Expect(getIn(namespace, "local-bot", &corev1.ConfigMap{}).Data).NotTo(HaveKey("binding.json"))
	})

	It("runs a Bot of a binding the place does not hold on its inbox, with no controller credential", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)

		reconcileBot(newBotReconciler(), bot)

		spec := getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template.Spec
		Expect(spec.Containers[0].Args).To(Equal(append(botFileArgs(),
			"--connector-url", botConnectorURL,
			"--connector-trust-file", "/etc/garam-bot/connector/ca.crt",
			"--workspace-credential-file", "/var/run/secrets/garam-connector/workspace-token",
			"--inbox-dir", "/run/garam-bot/inbox",
		)))
		Expect(projectedTokens(spec)).To(HaveLen(1), "no token of interface 6's audience is projected")
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting))
	})

	It("gives no controller binding, and waits for no binding's trust, where the manager has no connector", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		r.ConnectorURL, binding(r).Trust.ConfigMap = "", "unpublished-trust"

		reconcileBot(r, bot)

		Expect(getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template.Spec.Containers[0].Args).
			To(Equal(append(botFileArgs(), "--inbox-dir", "/run/garam-bot/inbox")))
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting), "it waits for a trust it would not use")
	})

	It("builds no Pod for a Bot of a controller binding while the release has published no trust of it", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		for name, data := range map[string]map[string]string{"unpublished-trust": nil, "empty-trust": {trustKeyForTest: ""}} {
			if data != nil {
				trust := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: botReleaseNS}}
				Expect(createOrUpdate(trust, func() { trust.Data = data })).To(Succeed())
			}
			binding(r).Trust.ConfigMap, binding(r).Cache = name, trustCache(name)

			reconcileBot(r, bot)

			Expect(absentIn(namespace, "mira", &appsv1.StatefulSet{})).To(BeTrue(), name)
			Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonWaitingForTrust), name)
			Expect(runningOf(namespace, "mira").Message).To(ContainSubstring("controller binding "+botBinding), name)
		}

		binding(r).Trust.ConfigMap, binding(r).Cache = botBindingTrust, trustCache(botBindingTrust)
		reconcileBot(r, bot)
		Expect(absentIn(namespace, "mira", &appsv1.StatefulSet{})).To(BeFalse(), "it starts once the trust is published")
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting))
	})

	It("copies a binding's trust again once it changes, and is woken by its change", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := withBinding(newBotReconciler())
		reconcileBot(r, bot)
		trust := getIn(botReleaseNS, botBindingTrust, &corev1.ConfigMap{})
		replaced := botControllerCA + botControllerCA
		Expect(createOrUpdate(trust, func() { trust.Data = map[string]string{trustKeyForTest: replaced} })).To(Succeed())
		DeferCleanup(func() {
			Expect(createOrUpdate(trust, func() { trust.Data = map[string]string{trustKeyForTest: botControllerCA} })).To(Succeed())
		})
		Eventually(func(g Gomega) {
			seen := &corev1.ConfigMap{}
			g.Expect(binding(r).Cache.Get(ctx, client.ObjectKeyFromObject(trust), seen)).To(Succeed())
			g.Expect(seen.Data[trustKeyForTest]).To(Equal(replaced))
		}).WithTimeout(10*time.Second).Should(Succeed(), "the binding's cache sees the replaced trust")
		other := &corev1.ConfigMap{}
		Expect(apierrors.IsNotFound(binding(r).Cache.Get(ctx, client.ObjectKey{Namespace: botReleaseNS, Name: botTrustConfigMap}, other))).
			To(BeTrue(), "the binding's cache holds another ConfigMap of the release namespace")

		reconcileBot(r, bot)

		Expect(getIn(namespace, "mira-connector-trust", &corev1.ConfigMap{}).Data["controller-trust.crt"]).To(Equal(replaced))
		Expect(r.botsOfTrust(ctx, trust)).To(ContainElement(reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)}),
			"a change of the binding's trust wakes the Bot")
		Expect(newBotReconciler().botsOfTrust(ctx, trust)).To(BeEmpty(), "control: with no binding, its trust wakes nothing")
	})

	It("changes nothing when it reconciles the same Bot twice", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		reconcileBot(r, bot)
		versions := func() []string {
			return []string{
				getIn(namespace, "mira", &corev1.ServiceAccount{}).ResourceVersion,
				getIn(namespace, "mira-bot", &corev1.ConfigMap{}).ResourceVersion,
				getIn(namespace, "mira-connector-trust", &corev1.ConfigMap{}).ResourceVersion,
				getIn(namespace, "mira", &appsv1.StatefulSet{}).ResourceVersion,
				getIn(namespace, "mira", &botv1.Bot{}).ResourceVersion,
			}
		}
		first := versions()
		logged := &countingSink{}

		_, err := r.Reconcile(logf.IntoContext(ctx, logr.New(logged)),
			reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)})

		Expect(err).NotTo(HaveOccurred())
		Expect(versions()).To(Equal(first))
		Expect(logged.count("Reconciled an object of the Bot")).To(BeZero(), "no write is sent: %v", logged.lines)
	})

	It("marks the Pod of a garam-declared Bot alone with what the connector serves every Bot, once it says so", func() {
		namespace := newBotNamespace(botRelease, nil)
		declared := createMira(namespace)
		declared.Labels = map[string]string{botv1.LabelManagedBy: declaration.Controller}
		Expect(k8sClient.Update(ctx, declared)).To(Succeed())
		byHand := createBotOwned(namespace, "local", false)
		r := newBotReconciler()
		annotationsOf := func(bot *botv1.Bot) map[string]string {
			reconcileBot(r, bot)
			return getIn(namespace, bot.Name, &appsv1.StatefulSet{}).Spec.Template.Annotations
		}
		Expect(annotationsOf(declared)).NotTo(HaveKey("bot.garam.sh/default-tools"), "the connector serves none yet")

		trust := getIn(botReleaseNS, botTrustConfigMap, &corev1.ConfigMap{})
		trust.Data["default-tools"] = "hub"
		Expect(k8sClient.Update(ctx, trust)).To(Succeed())

		Expect(annotationsOf(declared)).To(HaveKeyWithValue("bot.garam.sh/default-tools", "hub"))
		Expect(annotationsOf(byHand)).NotTo(HaveKey("bot.garam.sh/default-tools"), "its Pod, and inbox, are kept")
	})

	It("copies the connector's trust bundle again once it changes, and is woken by its change", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		reconcileBot(r, bot)
		replaced := botTrustBundle + botTrustBundle
		publishTrust(replaced)

		reconcileBot(r, bot)

		Expect(getIn(namespace, "mira-connector-trust", &corev1.ConfigMap{}).Data["ca.crt"]).To(Equal(replaced))
		source := getIn(botReleaseNS, botTrustConfigMap, &corev1.ConfigMap{})
		Expect(r.botsOfTrust(ctx, source)).To(ContainElement(reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)}),
			"a change of the connector's bundle wakes the Bot")
		other := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "another", Namespace: botReleaseNS}}
		Expect(r.botsOfTrust(ctx, other)).To(BeEmpty(), "control: another ConfigMap of the namespace wakes nothing")
	})

	It("builds nothing in a namespace not claimed for its release, and says so once", func() {
		namespace := newBotNamespace("garam-system/another", nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		logged := &countingSink{}
		logCtx := logf.IntoContext(ctx, logr.New(logged))

		for range 2 {
			_, err := r.Reconcile(logCtx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)})
			Expect(err).NotTo(HaveOccurred())
		}

		for _, object := range []client.Object{&corev1.ServiceAccount{}, &appsv1.StatefulSet{}} {
			Expect(absentIn(namespace, "mira", object)).To(BeTrue(), "%T", object)
		}
		Expect(absentIn(namespace, "mira-bot", &corev1.ConfigMap{})).To(BeTrue())
		Expect(runningOf(namespace, "mira")).To(BeNil(), "nothing is written to the Bot")
		Expect(logged.count("its namespace is not claimed for this release")).To(Equal(1))

		// Control: the same Bot is built once the claim names this release.
		claimNamespace(namespace, botRelease)
		reconcileBot(r, bot)
		Expect(absentIn(namespace, "mira", &appsv1.StatefulSet{})).To(BeFalse())
		Expect(r.botsOfClaim(ctx, getIn(namespace, ClaimLeaseName, &coordinationv1.Lease{}))).
			To(ConsistOf(reconcile.Request{NamespacedName: client.ObjectKeyFromObject(bot)}), "the claim's change wakes the Bot")
		another := &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Name: "another-lease", Namespace: namespace}}
		Expect(r.botsOfClaim(ctx, another)).To(BeEmpty(), "control: another Lease of the namespace wakes nothing")
	})

	It("builds no Pod and reports waiting while the connector has published no trust bundle, for every Bot", func() {
		namespace := newBotNamespace(botRelease, nil)
		r := newBotReconciler()
		r.TrustConfigMap = "unpublished"

		for _, bot := range []*botv1.Bot{createMira(namespace), createBotOwned(namespace, "local", false)} {
			reconcileBot(r, bot)

			Expect(absentIn(namespace, bot.Name, &appsv1.StatefulSet{})).To(BeTrue(), bot.Name)
			running := runningOf(namespace, bot.Name)
			Expect(running).NotTo(BeNil(), bot.Name)
			Expect(running.Status).To(Equal(metav1.ConditionFalse), bot.Name)
			Expect(running.Reason).To(Equal(reasonWaitingForTrust), "%s: of a controller binding or of the cluster", bot.Name)
		}
	})

	It("writes the Bot's Running condition from its Pod's runtime container", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		reconcileBot(r, bot)
		Expect(runningOf(namespace, "mira").Reason).To(Equal(reasonStarting), "no Pod yet")

		set := getIn(namespace, "mira", &appsv1.StatefulSet{})
		pod := botPodOf(set, namespace)
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: botContainerName, Ready: true, Image: botImage,
			ImageID: botImage, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		reconcileBot(r, bot)
		running := runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionTrue))
		Expect(running.ObservedGeneration).To(Equal(int64(1)))

		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: botContainerName, Image: botImage, ImageID: botImage,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 1, Reason: "Error", Message: "BotInvalid: /etc/garam-bot/bot/bot.yaml holds no Bot"}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		reconcileBot(r, bot)
		running = runningOf(namespace, "mira")
		Expect(running.Status).To(Equal(metav1.ConditionFalse))
		Expect(running.Reason).To(Equal("BotInvalid"), "the reason the runtime's termination message names")
		Expect(running.Message).To(Equal("/etc/garam-bot/bot/bot.yaml holds no Bot"))
	})

	It("reads no Pod its StatefulSet does not control", func() {
		namespace := newBotNamespace(botRelease, nil)
		bot := createMira(namespace)
		r := newBotReconciler()
		reconcileBot(r, bot)
		pod := botPodOf(nil, namespace)
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: botContainerName, Ready: true, Image: botImage,
			ImageID: botImage, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())

		reconcileBot(r, bot)

		Expect(runningOf(namespace, "mira").Status).To(Equal(metav1.ConditionFalse),
			"a ready Pod of the Bot's name that its StatefulSet does not control reports nothing")
	})

	It("builds a Pod a PodSecurity restricted namespace admits", func() {
		namespace := newBotNamespace(botRelease, map[string]string{"pod-security.kubernetes.io/enforce": "restricted"})
		bot := createMira(namespace)
		reconcileBot(newBotReconciler(), bot)
		set := getIn(namespace, "mira", &appsv1.StatefulSet{})

		admitted := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "admitted", Namespace: namespace},
			Spec: *set.Spec.Template.Spec.DeepCopy()}
		Expect(k8sClient.Create(ctx, admitted)).To(Succeed(), "the Bot's Pod is admitted")

		// Control: the same Pod without its container's restricted context is refused, so the namespace
		// enforces restricted.
		refused := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "refused", Namespace: namespace},
			Spec: *set.Spec.Template.Spec.DeepCopy()}
		refused.Spec.Containers[0].SecurityContext = nil
		err := k8sClient.Create(ctx, refused)
		Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
		Expect(err.Error()).To(ContainSubstring("restricted"))
	})
})

// botPodOf creates the Pod mira-0 of namespace from the Bot's StatefulSet's template, as the StatefulSet
// controller would, controlled by set where it is not nil. envtest runs no StatefulSet controller.
// botFileArgs are the runtime's arguments every Bot's Pod starts with: run, on its Bot file.
func botFileArgs() []string { return []string{"run", "--bot-file", "/etc/garam-bot/bot/bot.yaml"} }

// projectedTokens are the ServiceAccount tokens a Pod spec projects, in order.
func projectedTokens(spec corev1.PodSpec) []corev1.ServiceAccountTokenProjection {
	var tokens []corev1.ServiceAccountTokenProjection
	for _, volume := range spec.Volumes {
		if volume.Projected == nil {
			continue
		}
		for _, source := range volume.Projected.Sources {
			if source.ServiceAccountToken != nil {
				tokens = append(tokens, *source.ServiceAccountToken)
			}
		}
	}
	return tokens
}

func botPodOf(set *appsv1.StatefulSet, namespace string) *corev1.Pod {
	GinkgoHelper()
	template := getIn(namespace, "mira", &appsv1.StatefulSet{}).Spec.Template
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "mira-0", Namespace: namespace, Labels: template.Labels,
		Annotations: template.Annotations}, Spec: template.Spec}
	if set != nil {
		pod.OwnerReferences = []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "StatefulSet", Name: set.Name,
			UID: set.UID, Controller: ptr.To(true)}}
	}
	Expect(k8sClient.Create(ctx, pod)).To(Succeed())
	return pod
}

// countingSink counts the log lines whose message contains a text.
type countingSink struct {
	mu    sync.Mutex
	lines []string
}

func (s *countingSink) count(text string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, line := range s.lines {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

func (s *countingSink) Init(logr.RuntimeInfo)                   {}
func (s *countingSink) Enabled(int) bool                        { return true }
func (s *countingSink) Error(_ error, message string, _ ...any) { s.add(message) }
func (s *countingSink) Info(_ int, message string, _ ...any)    { s.add(message) }
func (s *countingSink) WithValues(...any) logr.LogSink          { return s }
func (s *countingSink) WithName(string) logr.LogSink            { return s }
func (s *countingSink) add(message string) {
	s.mu.Lock()
	s.lines = append(s.lines, message)
	s.mu.Unlock()
}
