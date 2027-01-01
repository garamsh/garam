package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// PluginStatus writes what the places read of a Bot's plugins and services to its status subresource, by
// a merge patch of status.plugins and status.workspaceRestartObserved, and of the conditions where its
// ServicesAvailable one changes, which keeps the others the manager writes (interface 1 PLUG-2, PLUG-3,
// STA-3).
type PluginStatus struct {
	Client client.Client
}

var _ workspaceaccess.PluginStatusWriter = PluginStatus{}

// NewPluginStatus writes Bots' status through a client of cfg that has no cache.
func NewPluginStatus(cfg *rest.Config) (PluginStatus, error) {
	c, err := statusClient(cfg)
	if err != nil {
		return PluginStatus{}, err
	}
	return PluginStatus{Client: c}, nil
}

// statusClient reads Bots live and writes their status through cfg.
func statusClient(cfg *rest.Config) (client.Client, error) {
	scheme := runtime.NewScheme()
	if err := botv1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("build the Bot status client: %w", err)
	}
	return c, nil
}

// withServices answers the Bot's conditions with its ServicesAvailable one set from report, or removed
// where report is nil, and whether that changed them (STA-3).
func withServices(
	generation int64, held []metav1.Condition, report *workspaceaccess.ServicesReport,
) ([]metav1.Condition, bool) {
	conditions := slices.Clone(held)
	if report == nil {
		before := len(conditions)
		conditions = slices.DeleteFunc(conditions, func(c metav1.Condition) bool { return c.Type == botv1.ConditionServicesAvailable })
		return conditions, len(conditions) != before
	}
	want := metav1.Condition{
		Type: botv1.ConditionServicesAvailable, Status: metav1.ConditionTrue, Reason: botv1.ReasonServicesReached,
		ObservedGeneration: generation,
	}
	if len(report.Unavailable) > 0 {
		want.Status, want.Reason = metav1.ConditionFalse, botv1.ReasonNoRoute
		want.Message = servicesMessage(report)
	}
	changed := apimeta.SetStatusCondition(&conditions, want)
	return conditions, changed
}

// servicesMessage is the display text of a False ServicesAvailable condition.
func servicesMessage(report *workspaceaccess.ServicesReport) string {
	message := "the bot's workspace is given no connection to " + strings.Join(report.Unavailable, ", ")
	if len(report.ProviderNamed) > 0 {
		message += "; a ModelProvider of the cluster is named " + strings.Join(report.ProviderNamed, ", ") +
			", and a service cannot share its name"
	}
	return message
}

// WritePlugins patches the Bot of uid where its status differs from report. A Bot that is gone or was
// made again is left alone.
func (p PluginStatus) WritePlugins(ctx context.Context, bot workspaceaccess.Bot, uid string, report workspaceaccess.PluginReport) error {
	var held botv1.Bot
	err := p.Client.Get(ctx, client.ObjectKey{Namespace: bot.Namespace, Name: bot.Name}, &held)
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("read the Bot %s: %w", bot, err)
	case string(held.UID) != uid:
		return nil
	}
	var observed *metav1.Time
	if !report.RestartObserved.IsZero() {
		observed = &metav1.Time{Time: report.RestartObserved}
	}
	conditions, conditionsChanged := withServices(held.Generation, held.Status.Conditions, report.Services)
	if equality.Semantic.DeepEqual(held.Status.Plugins, report.Plugins) &&
		equality.Semantic.DeepEqual(held.Status.WorkspaceRestartObserved, observed) && !conditionsChanged {
		return nil
	}
	status := map[string]any{"plugins": nil, "workspaceRestartObserved": nil}
	meta := map[string]any{uidKey: uid}
	if conditionsChanged {
		// The list is one value of a merge patch, so the manager's own conditions ride with it, and the
		// patch holds the version they were read at: a write of the manager between the two is a conflict
		// this pass retries, not a condition lost.
		status["conditions"] = conditions
		meta["resourceVersion"] = held.ResourceVersion
	}
	if len(report.Plugins) > 0 {
		status["plugins"] = report.Plugins
	}
	if observed != nil {
		status["workspaceRestartObserved"] = observed
	}
	raw, err := json.Marshal(map[string]any{
		metadataKey: meta,
		statusKey:   status,
	})
	if err != nil {
		return fmt.Errorf("encode the Bot's plugin states: %w", err)
	}
	if err := p.Client.Status().Patch(ctx, &held, client.RawPatch(types.MergePatchType, raw)); err != nil {
		return fmt.Errorf("write the plugin states of the Bot %s: %w", bot, err)
	}
	return nil
}
