package kube

import (
	"context"
	"encoding/json"
	"fmt"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// PluginStatus writes what the places read of a Bot's plugins to its status subresource, by a merge
// patch of status.plugins and status.workspaceRestartObserved alone, so the conditions the manager
// writes are kept (interface 1 PLUG-2, PLUG-3).
type PluginStatus struct {
	Client client.Client
}

var _ workspaceaccess.PluginStatusWriter = PluginStatus{}

// NewPluginStatus writes Bots' status through a client of cfg that has no cache.
func NewPluginStatus(cfg *rest.Config) (PluginStatus, error) {
	scheme := runtime.NewScheme()
	if err := botv1.AddToScheme(scheme); err != nil {
		return PluginStatus{}, err
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return PluginStatus{}, fmt.Errorf("build the Bot status client: %w", err)
	}
	return PluginStatus{Client: c}, nil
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
	if equality.Semantic.DeepEqual(held.Status.Plugins, report.Plugins) &&
		equality.Semantic.DeepEqual(held.Status.WorkspaceRestartObserved, observed) {
		return nil
	}
	status := map[string]any{"plugins": nil, "workspaceRestartObserved": nil}
	if len(report.Plugins) > 0 {
		status["plugins"] = report.Plugins
	}
	if observed != nil {
		status["workspaceRestartObserved"] = observed
	}
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"uid": uid},
		"status":   status,
	})
	if err != nil {
		return fmt.Errorf("encode the Bot's plugin states: %w", err)
	}
	if err := p.Client.Status().Patch(ctx, &held, client.RawPatch(types.MergePatchType, raw)); err != nil {
		return fmt.Errorf("write the plugin states of the Bot %s: %w", bot, err)
	}
	return nil
}
