package controller

import (
	"context"
	"fmt"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// provenance is whether the manager runs a Bot, by who declared it (garam ADR 0442 decision 14).
type provenance int

const (
	// served is a Bot the manager runs: garam's own, or any where garam is not connected.
	served provenance = iota
	// notGarams is a Bot that does not carry the marker of the cluster's record.
	notGarams
	// notKnown is a Bot marked as garam's while the connector has published no record to check it against.
	notKnown
)

// whose answers whether the manager runs bot.
func (r *BotReconciler) whose(ctx context.Context, bot *botv1.Bot) (provenance, error) {
	if !r.GaramConnected {
		return served, nil
	}
	marker, err := declaration.MarkerOf(bot)
	if err != nil {
		return notGarams, nil // a malformed marker is no whole one
	}
	if _, garamOwned := marker.Garam(); !garamOwned {
		return notGarams, nil
	}
	published := &corev1.ConfigMap{}
	err = r.Get(ctx, client.ObjectKey{Namespace: r.TrustNamespace, Name: r.TrustConfigMap}, published)
	if err != nil && !apierrors.IsNotFound(err) {
		return notKnown, fmt.Errorf("read the cluster's record: %w", err)
	}
	switch record := published.Data[declaration.RecordKey]; {
	case record == "":
		return notKnown, nil
	case !declaration.OfRecord(bot, record):
		return notGarams, nil
	}
	return served, nil
}

const (
	// reasonStopped is interface 1's STA-2 reason of a Bot that nothing runs.
	reasonStopped = "Stopped"

	messageNotFromGaram = "garam did not declare this Bot, and a cluster connected to garam runs garam's Bots alone. " +
		"Its workspace and its files are kept."
	messageWorksFor = "A cluster runs no Bot that works for another (spec.worksFor)."
)

// standDown ends the process of a Bot the manager does not run and says why on it. It scales the Bot's
// StatefulSet to none and builds nothing; the Bot, its workspace and its files are left as they are. Its
// tools' copy goes, as nothing refreshes it now.
func (r *BotReconciler) standDown(ctx context.Context, bot *botv1.Bot, reason, message string) error {
	set := &appsv1.StatefulSet{}
	err := r.Get(ctx, client.ObjectKeyFromObject(bot), set)
	switch {
	case apierrors.IsNotFound(err):
	case err != nil:
		return fmt.Errorf("read the Bot's StatefulSet: %w", err)
	case metav1.IsControlledBy(set, bot) && ptr.Deref(set.Spec.Replicas, 1) != 0:
		set.Spec.Replicas = ptr.To[int32](0)
		if err := r.Update(ctx, set); err != nil {
			return fmt.Errorf("scale the Bot's StatefulSet to none: %w", err)
		}
		logf.FromContext(ctx).Info("Stopped the process of a Bot this manager does not run", "reason", reason)
	}
	if r.Tools != nil {
		if err := removeTools(ctx, r.Client, r.Tools.Namespace, bot.UID); err != nil {
			return err
		}
	}
	setBotCondition(bot, bot.Generation, metav1.ConditionFalse, reason, message)
	meta.SetStatusCondition(&bot.Status.Conditions, metav1.Condition{
		Type: botv1.ConditionAvailable, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: bot.Generation,
	})
	return r.writeBotStatus(ctx, bot)
}

// clearNotFromGaram takes off a Bot that runs what standDown said of it.
func clearNotFromGaram(bot *botv1.Bot) {
	available := meta.FindStatusCondition(bot.Status.Conditions, botv1.ConditionAvailable)
	if available != nil && available.Reason == botv1.ReasonNotFromGaram {
		meta.RemoveStatusCondition(&bot.Status.Conditions, botv1.ConditionAvailable)
	}
}
