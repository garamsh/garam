package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinehost"
)

// The annotations the default cluster's connector sets on each Bot it applies, which give the size of
// the Machine the organization's plan gives it. A Bot carrying none gets the manager's own size.
const (
	annotationMachineCPU    = "bot.garam.sh/machine-cpu"
	annotationMachineMemory = "bot.garam.sh/machine-memory"
	annotationMachineDisk   = "bot.garam.sh/machine-disk"
)

// The annotations the default cluster's connector sets on a Bot that reaches its model by its
// organization's model key (garam ADR-0307 decision 5, ADR-0312): the llm secret its Machine binds, the
// model API's host:port, and the engine's variables as a JSON object. A Bot carrying none reaches no
// model through the Machine's gateway.
const (
	annotationLLMBinding = "llm.garam.sh/binding"
	annotationLLMHost    = "llm.garam.sh/host"
	annotationLLMEnv     = "llm.garam.sh/env"
)

// Reasons of a Bot's conditions where its Machine, and not a Pod, runs it.
const (
	// reasonQueued is a Bot that waits for the cluster's cap of Machines or its memory: the reason of
	// its Running condition, and of its Available condition, STA-2's Queued from interface 1's release
	// 0.12.0, whose message carries its place as "position N of M".
	reasonQueued = "Queued"
	// reasonRefused is a Bot the workspace provider cannot host, whose Available condition is Failed.
	reasonRefused = "Refused"
	// reasonDiskFull is a Bot whose Machine the host stopped because its data volume, the size the
	// organization's plan gives it, was full: the reason of its Running condition, and of its Available
	// condition, STA-2's DiskFull from interface 1's release 0.12.0.
	reasonDiskFull = "DiskFull"
	// reasonEgressLimit is a Bot whose Machine its place stopped for its egress: STA-2's EgressLimit
	// from interface 1's release 0.11.0.
	reasonEgressLimit = "EgressLimit"
	// reasonStoppedByPlace is a Bot whose Machine its place stopped for a reason this release does not
	// name, whose Available condition is reasonStopped.
	reasonStoppedByPlace = "StoppedByPlace"
	// reasonStopped is STA-2's Stopped: nothing runs the Bot.
	reasonStopped = "Stopped"
)

// machinePoll is how soon a Bot hosted in a Machine is looked at again, for a process that ended. A
// Machine that frees a place wakes the queued Bots at once (wakeQueue).
const machinePoll = 15 * time.Second

// +kubebuilder:rbac:groups=bot.garam.sh,resources=bots,verbs=get;list;watch
// +kubebuilder:rbac:groups=bot.garam.sh,resources=bots/status,verbs=update

// reconcileMachine hosts one Bot in a Machine in place of a StatefulSet, and writes where it is in its
// conditions: queued behind the cluster's cap, refused by the provider, starting or running. It deletes
// the Machine of each Bot that is gone, and builds no Pod for any.
func (r *BotReconciler) reconcileMachine(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	bots := &botv1.BotList{}
	if err := r.List(ctx, bots); err != nil {
		return ctrl.Result{}, fmt.Errorf("list the Bots: %w", err)
	}
	live := make(map[types.UID]bool, len(bots.Items))
	var self *botv1.Bot
	for i := range bots.Items {
		bot := &bots.Items[i]
		if !bot.DeletionTimestamp.IsZero() {
			continue
		}
		live[bot.UID] = true
		if client.ObjectKeyFromObject(bot) == req.NamespacedName {
			self = bot
		}
	}
	freed, err := r.Machines.Sweep(ctx, live)
	if err != nil {
		return ctrl.Result{}, err
	}
	if freed {
		r.wakeQueue()
	}
	r.forgetMachineTokens(live)
	if self == nil {
		return ctrl.Result{}, nil
	}
	claimed, holder, err := r.claimed(ctx, self.Namespace)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !claimed {
		if _, logged := r.unclaimed.LoadOrStore(self.UID, true); !logged {
			logf.FromContext(ctx).Info("Hosting nothing for the Bot: its namespace is not claimed for this release",
				"release", r.Release, "claim", holder)
		}
		return ctrl.Result{}, nil
	}
	r.unclaimed.Delete(self.UID)

	request, err := r.machineRequest(self)
	if err != nil {
		setBotCondition(self, metav1.ConditionFalse, reasonRefused, err.Error())
		setAvailable(self, reasonFailed, "Refused: "+err.Error())
		return ctrl.Result{}, r.writeBotStatus(ctx, self)
	}
	credentials, renew, err := r.machineCredentials(ctx, self)
	switch {
	case errors.Is(err, errWaitingForTrust):
		message := "The connector has published no trust bundle in " + r.TrustNamespace + "/" + r.TrustConfigMap + " yet."
		setBotCondition(self, metav1.ConditionFalse, reasonWaitingForTrust, message)
		setAvailable(self, reasonStarting, message)
		return ctrl.Result{RequeueAfter: machinePoll}, r.writeBotStatus(ctx, self)
	case err != nil:
		return ctrl.Result{}, err
	}
	request.Credentials = credentials
	waiting, err := r.machineQueue(ctx, bots.Items)
	if err != nil {
		return ctrl.Result{}, err
	}
	placement, err := r.Machines.Place(ctx, request, waiting)
	if err != nil {
		return ctrl.Result{}, err
	}
	if placement.Freed {
		r.wakeQueue()
	}
	setPlacement(self, placement, r.MachineCap)
	// A Bot is looked at again within machinePoll, and by the time its Machine's token is due for renewal
	// where that is sooner.
	requeue := machinePoll
	if credentials != nil {
		requeue = min(requeue, max(renew, time.Second))
	}
	return ctrl.Result{RequeueAfter: requeue}, r.writeBotStatus(ctx, self)
}

// machineRequest is the Bot as the host is asked to place it.
func (r *BotReconciler) machineRequest(bot *botv1.Bot) (machinehost.Request, error) {
	size, err := r.machineSize(bot)
	if err != nil {
		return machinehost.Request{}, err
	}
	file, err := botFile(bot)
	if err != nil {
		return machinehost.Request{}, fmt.Errorf("render the Bot file: %w", err)
	}
	model, err := machineModel(bot)
	if err != nil {
		return machinehost.Request{}, err
	}
	request := machinehost.Request{UID: bot.UID, Created: bot.CreationTimestamp.Time, Size: size, BotFile: file, Model: model}
	if bot.Spec.WorkspaceStart != nil {
		request.StartAsked = bot.Spec.WorkspaceStart.Time
	}
	return request, nil
}

// machineModel is the model key binding the Bot's annotations give, nil where it carries none. A Bot
// that carries one of the three annotations without the others, or an env that is not a JSON object of
// strings, is refused: its engine would have no key or no gateway to reach.
func machineModel(bot *botv1.Bot) (*machinehost.Model, error) {
	binding, hasBinding := bot.Annotations[annotationLLMBinding]
	host, hasHost := bot.Annotations[annotationLLMHost]
	encoded, hasEnv := bot.Annotations[annotationLLMEnv]
	if !hasBinding && !hasHost && !hasEnv {
		return nil, nil
	}
	if binding == "" || host == "" || encoded == "" {
		return nil, fmt.Errorf("the annotations %s, %s and %s are given together, each not empty",
			annotationLLMBinding, annotationLLMHost, annotationLLMEnv)
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(encoded), &env); err != nil || len(env) == 0 {
		return nil, fmt.Errorf("the annotation %s is not a JSON object of the engine's variables", annotationLLMEnv)
	}
	return &machinehost.Model{Binding: binding, Host: host, Env: env}, nil
}

// machineQueue is every Bot of a claimed namespace that is to be hosted, as the host orders them.
func (r *BotReconciler) machineQueue(ctx context.Context, bots []botv1.Bot) ([]machinehost.Request, error) {
	claims := map[string]bool{}
	var out []machinehost.Request
	for i := range bots {
		bot := &bots[i]
		if !bot.DeletionTimestamp.IsZero() {
			continue
		}
		claimed, known := claims[bot.Namespace]
		if !known {
			var err error
			if claimed, _, err = r.claimed(ctx, bot.Namespace); err != nil {
				return nil, err
			}
			claims[bot.Namespace] = claimed
		}
		if !claimed {
			continue
		}
		request, err := r.machineRequest(bot)
		if err != nil {
			// A Bot whose size is unreadable is refused on its own reconcile and holds no place.
			continue
		}
		request.BotFile = nil
		out = append(out, request)
	}
	return out, nil
}

// machineSize is the size of the Machine the Bot's annotations give, each field the manager's own where
// the Bot names none.
func (r *BotReconciler) machineSize(bot *botv1.Bot) (machinehost.Size, error) {
	size := r.Machines.SizeOf(nil)
	if value, ok := bot.Annotations[annotationMachineCPU]; ok {
		cpu, err := strconv.ParseUint(value, 10, 32)
		if err != nil || cpu == 0 {
			return size, fmt.Errorf("the annotation %s is %q, not a whole number of CPUs above zero", annotationMachineCPU, value)
		}
		size.CPU = uint32(cpu)
	}
	for annotation, target := range map[string]*uint64{
		annotationMachineMemory: &size.MemoryBytes, annotationMachineDisk: &size.DiskBytes,
	} {
		value, ok := bot.Annotations[annotation]
		if !ok {
			continue
		}
		quantity, err := resource.ParseQuantity(value)
		if err != nil || quantity.Sign() <= 0 {
			return size, fmt.Errorf("the annotation %s is %q, not a quantity above zero", annotation, value)
		}
		*target = uint64(quantity.Value())
	}
	return size, nil
}

// setPlacement writes where the Bot is in being hosted into its Running and Available conditions. A Bot
// whose process runs has its Available condition left to what reports it: nothing here knows whether
// the bot can take a message.
func setPlacement(bot *botv1.Bot, placement machinehost.Placement, capacity int) {
	switch placement.State {
	case machinehost.Queued:
		message := fmt.Sprintf("Waiting for a machine: position %d of %d in the queue. The cluster runs at most %d machines at once.",
			placement.Position, placement.Waiting, capacity)
		setBotCondition(bot, metav1.ConditionFalse, reasonQueued, message)
		setAvailable(bot, reasonQueued, message)
	case machinehost.Refused:
		setBotCondition(bot, metav1.ConditionFalse, reasonRefused, placement.Reason)
		setAvailable(bot, reasonFailed, "Refused: "+placement.Reason)
	case machinehost.Stopped:
		setStopped(bot, placement.StopReason, placement.StartRefused)
	case machinehost.Starting:
		message := "The bot's machine is starting."
		if placement.Reason != "" {
			message = placement.Reason
		}
		setBotCondition(bot, metav1.ConditionFalse, reasonStarting, message)
		setAvailable(bot, reasonStarting, message)
	default:
		message := "The runtime runs in the bot's machine."
		if placement.Reason != "" {
			message = placement.Reason
		}
		setBotCondition(bot, metav1.ConditionTrue, reasonBotRunning, message)
		setRuntimeAvailability(bot, placement.Availability)
	}
}

// setRuntimeAvailability writes into a Running Bot's Available condition what its runtime last said of
// it, read from the runtime's status in the Machine, and removes the condition where the host read
// nothing fresh: nothing else knows whether the bot can take a message.
func setRuntimeAvailability(bot *botv1.Bot, availability *machinehost.Availability) {
	if availability == nil {
		meta.RemoveStatusCondition(&bot.Status.Conditions, botv1.ConditionAvailable)
		return
	}
	status, message := metav1.ConditionFalse, "The runtime in the bot's machine says it cannot take a message: "+
		availability.Reason+"."
	if availability.Available {
		status, message = metav1.ConditionTrue, "The runtime in the bot's machine can take a message."
	}
	meta.SetStatusCondition(&bot.Status.Conditions, metav1.Condition{
		Type: botv1.ConditionAvailable, Status: status, Reason: availability.Reason, Message: message,
		ObservedGeneration: bot.Generation,
	})
}

// setStopped writes why the Bot's Machine is stopped into its Running and Available conditions, and,
// for a Machine stopped again after a start on a word, why that start was refused.
func setStopped(bot *botv1.Bot, stopReason, startRefused string) {
	const stays = " It stays stopped until someone answerable for the bot starts it."
	switch stopReason {
	case machinehost.StopDiskFull:
		message := "The bot's machine was stopped: its data volume, the disk the organization's plan gives it, is full." + stays
		if startRefused != "" {
			message += " " + startRefused
		}
		setBotCondition(bot, metav1.ConditionFalse, reasonDiskFull, message)
		setAvailable(bot, reasonDiskFull, message)
	case workspace.StopEgressLimit:
		message := "The cluster stopped the bot's machine for its egress: more tries at a mail port, or more new " +
			"connections, than it allows." + stays
		setBotCondition(bot, metav1.ConditionFalse, reasonEgressLimit, message)
		setAvailable(bot, reasonEgressLimit, message)
	default:
		message := "The cluster stopped the bot's machine: " + stopReason + "." + stays
		setBotCondition(bot, metav1.ConditionFalse, reasonStoppedByPlace, message)
		setAvailable(bot, reasonStopped, message)
	}
}

// setAvailable writes bot's Available condition (STA-2), for the generation it was built from.
func setAvailable(bot *botv1.Bot, reason, message string) {
	meta.SetStatusCondition(&bot.Status.Conditions, metav1.Condition{
		Type: botv1.ConditionAvailable, Status: metav1.ConditionFalse, Reason: reason, Message: message,
		ObservedGeneration: bot.Generation,
	})
}

// machineQueueSource is the source of the wakes of the queued Bots, which wakeQueue sends.
func (r *BotReconciler) machineQueueSource() source.Source {
	r.machineWake = make(chan event.GenericEvent, 1)
	return source.Channel(r.machineWake, handler.EnqueueRequestsFromMapFunc(r.queuedBots))
}

// wakeQueue asks for every queued Bot to be reconciled now, after a Machine freed a place, so the
// first Bot of the queue takes it without waiting for its next poll. A wake already pending covers
// this one: queuedBots lists the queue when it is taken.
func (r *BotReconciler) wakeQueue() {
	if r.machineWake == nil {
		return
	}
	select {
	case r.machineWake <- event.GenericEvent{Object: &botv1.Bot{}}:
	default:
	}
}

// queuedBots maps a wake to every Bot whose Running condition says it waits in the queue.
func (r *BotReconciler) queuedBots(ctx context.Context, _ client.Object) []reconcile.Request {
	bots := &botv1.BotList{}
	if err := r.List(ctx, bots); err != nil {
		logf.FromContext(ctx).Error(err, "Listing the Bots to wake the queue")
		return nil
	}
	var out []reconcile.Request
	for i := range bots.Items {
		running := meta.FindStatusCondition(bots.Items[i].Status.Conditions, botv1.ConditionRunning)
		if running != nil && running.Reason == reasonQueued {
			out = append(out, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&bots.Items[i])})
		}
	}
	return out
}
