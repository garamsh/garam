package controller

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

// ClaimLeaseName is the Lease that claims a watched namespace for one release of the connector chart,
// its holderIdentity `<release-namespace>/<release-name>` (connector.md §Declarations and ownership,
// CLAIM-2). The manager reads it and never writes it.
// tracerName is the name of the tracer the reconciler's spans come from.
const tracerName = "github.com/garamsh/garam/bot/operator/internal/controller"

const ClaimLeaseName = "garam-connector-claim"

// BotReconciler runs each Bot of a namespace claimed for its release as one StatefulSet of one of the
// garam-bot runtime, which obtains the bot's token from the connector (ADR 0090, ADR 0097, ADR 0098).
type BotReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	// Image is the garam-bot runtime image, by digest.
	Image string
	// Release is the connector chart's release, `<namespace>/<name>`: a namespace is acted in only
	// while its claim names it (ADR 0091 decision 1).
	Release string
	// TrustNamespace, TrustConfigMap and TrustKey name the connector's published trust bundle, which is
	// copied into each Bot's namespace and mounted into its Pod.
	TrustNamespace string
	TrustConfigMap string
	TrustKey       string
	// WorkspaceAudience is the audience of the second token projected into every Bot's Pod, for
	// interface 7 (garam-bot-operator ADR 0099 decision 12).
	WorkspaceAudience string
	// ConnectorURL is the connector, as the runtime reaches it, and empty where the chart runs none, so
	// no Bot reaches one. Audience is the audience of interface 6's token, projected for a Bot of a
	// controller binding alone.
	ConnectorURL string
	Audience     string
	// Bindings are the place's controller bindings by name (operator ADR 0113). A Bot whose
	// bot.garam.sh/managed-by names one is given its controller's token and the binding's message
	// source; any other runs on its inbox with no controller token (ADR 0051 decision 2).
	Bindings map[string]*ControllerBinding

	// GaramConnected is whether the connector is connected to garam. A Bot then runs only where it carries
	// the whole marker of the cluster's record, which the connector publishes under declaration.RecordKey
	// of the trust ConfigMap (garam ADR 0442 decision 14).
	GaramConnected bool

	// Tools is where each Bot's tools are copied for the chart's tool proxy, and nil where the proxy is
	// off. Where it is set, every claimed Bot is reconciled again each toolRefresh.
	Tools *Tools

	// Bodies reads the API server and no cache, and is nil where bodies are off (bot ADR 0153). Where it is set,
	// each Bot's Pod names its engine, and a change of engine to or from the body waits for the connector's word.
	Bodies client.Reader

	// unclaimed holds each Bot already logged as standing in a namespace not claimed for Release, so
	// it is logged once while that lasts.
	unclaimed sync.Map
	// refused holds each Bot's federated tool already logged as of an audience of the place's own, by
	// the Bot's UID and the tool's name, so it is logged once while that lasts.
	refused sync.Map
}

// +kubebuilder:rbac:groups=bot.garam.sh,resources=bots,verbs=get;list;watch
// +kubebuilder:rbac:groups=bot.garam.sh,resources=bots/status,verbs=update
// +kubebuilder:rbac:groups=apps,resources=statefulsets,verbs=get;list;watch;create;update;delete
// +kubebuilder:rbac:groups="",resources=serviceaccounts,verbs=get;list;watch;create;update
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;delete
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups=coordination.k8s.io,resources=leases,verbs=get;list;watch
//
// The tool copy's rights on Secrets carry no marker: config/ binds the generated ClusterRole
// cluster-wide, and a manager there runs with the tool proxy off, which holds no Secret right (operator
// ADR 0101 decision 3). They are in config/rbac/tool_role.yaml, which nothing in config/ binds and the
// chart narrows to Roles where the proxy is on (ADR 0105).

// Reconcile builds a Bot's ServiceAccount, Bot file, trust copy and StatefulSet, each owned by the Bot,
// copies its tools where Tools is set, and writes its Running condition from its Pod. Of a Bot whose
// namespace is not claimed for this release it builds nothing, and removes its tools where Tools is set.
// A Bot garam did not declare it stands down where GaramConnected is set.
func (r *BotReconciler) Reconcile(ctx context.Context, req ctrl.Request) (result ctrl.Result, err error) {
	bot := &botv1.Bot{}
	if err := r.Get(ctx, req.NamespacedName, bot); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// The span continues the trace of the request that wrote the Bot's declaration, which the connector put
	// on the Bot (DECL-18), and names the Bot's namespace and name alone.
	ctx, span := otel.Tracer(tracerName).Start(
		propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": bot.Annotations[declaration.AnnotationTraceparent]}),
		"reconcile Bot", trace.WithAttributes(attribute.String("k8s.namespace.name", bot.Namespace),
			attribute.String("garam.bot.name", bot.Name)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "the reconcile failed")
		}
		span.End()
	}()
	if !bot.DeletionTimestamp.IsZero() {
		// The garbage collector removes what the Bot owns.
		return ctrl.Result{}, nil
	}
	claimed, holder, err := r.claimed(ctx, bot.Namespace)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !claimed {
		if _, logged := r.unclaimed.LoadOrStore(bot.UID, true); !logged {
			logf.FromContext(ctx).Info("Building nothing for the Bot: its namespace is not claimed for this release",
				"release", r.Release, "claim", holder)
		}
		if r.Tools != nil {
			// A copy made while the namespace was claimed for this release is refreshed by nothing now, so
			// a revoked opt-in would never reach it: it goes (operator ADR 0105).
			if err := removeTools(ctx, r.Client, r.Tools.Namespace, bot.UID); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}
	r.unclaimed.Delete(bot.UID)
	if bot.Spec.WorksFor != nil {
		return ctrl.Result{}, r.standDown(ctx, bot, reasonStopped, messageWorksFor)
	}
	// ran is what its process is to run, and its generation what the Bot's status is of (STA-1).
	ran, err := r.asRun(ctx, bot)
	if err != nil {
		return ctrl.Result{}, err
	}
	switch whose, err := r.whose(ctx, bot); {
	case err != nil:
		return ctrl.Result{}, err
	case whose == notGarams:
		return ctrl.Result{}, r.standDown(ctx, bot, botv1.ReasonNotFromGaram, messageNotFromGaram)
	case whose == notKnown:
		setBotCondition(bot, ran.Generation, metav1.ConditionFalse, reasonWaitingForTrust, "The connector has published no cluster "+
			"record in "+r.TrustNamespace+"/"+r.TrustConfigMap+" yet.")
		return r.refresh(), r.writeBotStatus(ctx, bot)
	}
	clearNotFromGaram(bot)
	if r.Tools != nil {
		if err := r.copyTools(ctx, bot); err != nil {
			return ctrl.Result{}, err
		}
	}
	subjects, err := r.toolSubjectsOf(ctx, bot)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Every Bot reaches the connector for its workspace, so each waits for its trust; only a Bot of a
	// controller binding also has a controller token (garam-bot-operator ADR 0099 decision 12). With no connector, a Bot
	// reaches none.
	bundle := ""
	if r.ConnectorURL != "" {
		trust := &corev1.ConfigMap{}
		err = r.Get(ctx, client.ObjectKey{Namespace: r.TrustNamespace, Name: r.TrustConfigMap}, trust)
		if err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, fmt.Errorf("read the connector's trust bundle: %w", err)
		}
		if bundle = trust.Data[r.TrustKey]; bundle == "" {
			setBotCondition(bot, ran.Generation, metav1.ConditionFalse, reasonWaitingForTrust,
				"The connector has published no trust bundle in "+r.TrustNamespace+"/"+r.TrustConfigMap+" yet.")
			return r.refresh(), r.writeBotStatus(ctx, bot)
		}
	}
	// A label grants nothing: the token server resolves the Bot from what its controller applied
	// (interface 6's BOT-1), so a Bot marked by hand obtains no token from the binding it names.
	var controller *botController
	if binding := r.bindingOf(bot); binding != nil && r.ConnectorURL != "" {
		if controller, err = r.controllerOf(ctx, binding); err != nil {
			return ctrl.Result{}, err
		}
		if controller == nil {
			setBotCondition(bot, ran.Generation, metav1.ConditionFalse, reasonWaitingForTrust, "The release has published no trust of "+
				"the controller binding "+binding.Name+" in "+r.TrustNamespace+"/"+binding.Trust.ConfigMap+" yet.")
			return r.refresh(), r.writeBotStatus(ctx, bot)
		}
	}
	set, err := r.reconcileObjects(ctx, bot, ran, bundle, controller, subjects)
	if err != nil {
		return ctrl.Result{}, err
	}

	// Only the Pod the Bot's own StatefulSet controls reports on the Bot.
	pod := &corev1.Pod{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: bot.Namespace, Name: bot.Name + "-0"}, pod); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, fmt.Errorf("read the Bot's Pod: %w", err)
		}
		pod = nil
	} else if !metav1.IsControlledBy(pod, set) {
		pod = nil
	}
	setRunning(bot, ran.Generation, pod, set.Spec.Template.Annotations[annotationBotDigest], r.engineNote(bot, ran))
	return r.refresh(), r.writeBotStatus(ctx, bot)
}

// refresh is the result of a claimed Bot's reconcile: again within toolRefresh where its tools are
// copied, as no Secret it names is watched, and on its changes alone otherwise.
func (r *BotReconciler) refresh() ctrl.Result {
	if r.Tools == nil {
		return ctrl.Result{}
	}
	return ctrl.Result{RequeueAfter: toolRefresh}
}

// bindingOf answers the place's controller binding bot's marker names, nil for a Bot of the place
// itself, of a binding the place does not hold, or whose marker is malformed (OWN-4).
func (r *BotReconciler) bindingOf(bot *botv1.Bot) *ControllerBinding {
	management, err := botv1.ManagementOf(bot)
	if err != nil {
		return nil
	}
	return r.Bindings[management.Controller()]
}

// controllerOf is what a Bot of binding is given of it, nil while its trust is not published.
func (r *BotReconciler) controllerOf(ctx context.Context, binding *ControllerBinding) (*botController, error) {
	trust := &corev1.ConfigMap{}
	err := binding.Cache.Get(ctx, client.ObjectKey{Namespace: r.TrustNamespace, Name: binding.Trust.ConfigMap}, trust)
	switch {
	case apierrors.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the trust of the controller binding %s: %w", binding.Name, err)
	case trust.Data[binding.Trust.Key] == "":
		return nil, nil
	}
	file, err := binding.runtimeFile()
	if err != nil {
		return nil, err
	}
	return &botController{binding: binding, file: file, trust: trust.Data[binding.Trust.Key]}, nil
}

// claimed reports whether namespace's claim names Release, and the holder it names.
func (r *BotReconciler) claimed(ctx context.Context, namespace string) (bool, string, error) {
	lease := &coordinationv1.Lease{}
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ClaimLeaseName}, lease)
	switch {
	case apierrors.IsNotFound(err):
		return false, "", nil
	case err != nil:
		return false, "", fmt.Errorf("read the claim of %s: %w", namespace, err)
	case lease.Spec.HolderIdentity == nil:
		return false, "", nil
	}
	return *lease.Spec.HolderIdentity == r.Release, *lease.Spec.HolderIdentity, nil
}

// reconcileObjects creates or brings back each object the Bot runs on, every one controlled by the Bot,
// and answers the StatefulSet as the API server now holds it. ran is the Bot as its process runs it. bundle is the connector's trust bundle,
// and empty where the manager has no connector, so the Bot gets no trust copy. controller, where it is
// given, gives the Bot interface 6's credential too and its controller binding, in the Bot file's
// ConfigMap with the binding's trust in the trust copy, and subjects its federated tools' subjects.
func (r *BotReconciler) reconcileObjects(ctx context.Context, bot, ran *botv1.Bot, bundle string,
	controller *botController, subjects []toolSubject,
) (
	*appsv1.StatefulSet, error,
) {
	file, err := botFile(ran)
	if err != nil {
		return nil, fmt.Errorf("render the Bot file: %w", err)
	}
	var binding []byte
	if controller != nil {
		binding = controller.file
	}
	digest, err := botDigest(ran, binding)
	if err != nil {
		return nil, fmt.Errorf("digest the Bot's files: %w", err)
	}
	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: bot.Namespace} }
	account := &corev1.ServiceAccount{ObjectMeta: meta(bot.Name)}
	botConfig := &corev1.ConfigMap{ObjectMeta: meta(botFileConfigMapName(bot))}
	trustCopy := &corev1.ConfigMap{ObjectMeta: meta(trustCopyName(bot))}
	set := &appsv1.StatefulSet{ObjectMeta: meta(bot.Name)}
	type owned struct {
		object client.Object
		apply  func()
	}
	objects := []owned{
		{account, func() { applyServiceAccount(bot, account) }},
		{botConfig, func() {
			botConfig.Labels = botLabels(bot)
			held := botConfig.Data
			botConfig.Data = map[string]string{r.botFileNameOf(ran.Spec.Agent.Harness): string(file)}
			if r.Bodies != nil {
				// The Pod before may run until the next one replaces it, on the other engine's file.
				for _, name := range []string{botFileName, bodyBotFileName} {
					if was, ok := held[name]; ok && botConfig.Data[name] == "" {
						botConfig.Data[name] = was
					}
				}
			}
			if controller != nil {
				botConfig.Data[bindingFileName] = string(controller.file)
			}
		}},
	}
	if bundle != "" {
		objects = append(objects, owned{trustCopy, func() {
			trustCopy.Labels = botLabels(bot)
			trustCopy.Data = map[string]string{r.TrustKey: bundle}
			if controller != nil {
				trustCopy.Data[controllerTrustName] = controller.trust
			}
		}})
	}
	objects = append(objects, owned{set, func() { r.applyStatefulSet(ran, set, bundle != "", controller, subjects, digest) }})
	for _, object := range objects {
		operation, err := controllerutil.CreateOrUpdate(ctx, r.Client, object.object, func() error {
			object.apply()
			return controllerutil.SetControllerReference(bot, object.object, r.Scheme)
		})
		if err != nil {
			return nil, fmt.Errorf("create or update %T %s: %w", object.object, object.object.GetName(), err)
		}
		if operation != controllerutil.OperationResultNone {
			logf.FromContext(ctx).Info("Reconciled an object of the Bot", "kind", fmt.Sprintf("%T", object.object),
				"name", object.object.GetName(), "operation", operation)
		}
	}
	return set, nil
}

// writeBotStatus writes bot's status through the status subresource. An update that changes nothing
// is one the API server writes nothing for.
func (r *BotReconciler) writeBotStatus(ctx context.Context, bot *botv1.Bot) error {
	if err := r.Status().Update(ctx, bot); err != nil {
		return fmt.Errorf("write the Bot's status: %w", err)
	}
	return nil
}

// SetupWithManager sets the reconciler up with mgr. A Bot is woken by its namespace's claim, by what it
// owns, by its Pod, and by the connector's trust bundle and each controller binding's trust, whose
// every change is copied out.
func (r *BotReconciler) SetupWithManager(mgr ctrl.Manager) error {
	builder := ctrl.NewControllerManagedBy(mgr).
		For(&botv1.Bot{}).
		Watches(&coordinationv1.Lease{}, handler.EnqueueRequestsFromMapFunc(r.botsOfClaim)).
		Named("bot")
	for _, name := range slices.Sorted(maps.Keys(r.Bindings)) {
		builder = builder.WatchesRawSource(source.Kind(r.Bindings[name].Cache, client.Object(&corev1.ConfigMap{}),
			handler.EnqueueRequestsFromMapFunc(r.botsOfTrust)))
	}
	return builder.
		Owns(&appsv1.StatefulSet{}).
		Owns(&corev1.ServiceAccount{}).
		Owns(&corev1.ConfigMap{}).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(botOfPod)).
		Watches(&corev1.ConfigMap{}, handler.EnqueueRequestsFromMapFunc(r.botsOfTrust)).
		Complete(r)
}

// botOfPod maps a Bot's Pod to its Bot, by the labels its StatefulSet's template gives it.
func botOfPod(_ context.Context, pod client.Object) []reconcile.Request {
	labels := pod.GetLabels()
	if labels[labelName] != botAppName || labels[labelInstance] == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{
		Namespace: pod.GetNamespace(), Name: labels[labelInstance],
	}}}
}

// botsOfClaim maps a namespace's claim to every Bot of that namespace.
func (r *BotReconciler) botsOfClaim(ctx context.Context, lease client.Object) []reconcile.Request {
	if lease.GetName() != ClaimLeaseName {
		return nil
	}
	return r.botsIn(ctx, client.InNamespace(lease.GetNamespace()))
}

// botsOfTrust maps the connector's trust bundle, and each controller binding's trust, to every Bot, so
// a replaced certificate reaches each Bot's copy.
func (r *BotReconciler) botsOfTrust(ctx context.Context, configMap client.Object) []reconcile.Request {
	name := configMap.GetName()
	bound := slices.ContainsFunc(slices.Collect(maps.Values(r.Bindings)), func(b *ControllerBinding) bool {
		return b.Trust.ConfigMap == name
	})
	if configMap.GetNamespace() != r.TrustNamespace || (name != r.TrustConfigMap && !bound) {
		return nil
	}
	return r.botsIn(ctx)
}

func (r *BotReconciler) botsIn(ctx context.Context, options ...client.ListOption) []reconcile.Request {
	bots := &botv1.BotList{}
	if err := r.List(ctx, bots, options...); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list the Bots to wake")
		return nil
	}
	requests := make([]reconcile.Request, 0, len(bots.Items))
	for _, bot := range bots.Items {
		requests = append(requests, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&bot)})
	}
	return requests
}
