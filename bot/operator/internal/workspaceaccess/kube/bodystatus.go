package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// The members of a merge patch of a Bot's status.
const (
	metadataKey = "metadata"
	statusKey   = "status"
	uidKey      = "uid"
)

// conditionBodyReady says whether the body of a Bot on Adam runs, and why not (bot ADR 0153). It is the
// connector's own, and no name of interface 1.
const conditionBodyReady = "bot.garam.sh/BodyReady"

var _ workspaceaccess.BodyStatusWriter = PluginStatus{}

// WriteBody implements workspaceaccess.BodyStatusWriter. A Bot that is gone or was made again is left alone.
func (p PluginStatus) WriteBody(ctx context.Context, bot workspaceaccess.Bot, uid string, status *workspace.Status) error {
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
	conditions := slices.Clone(held.Status.Conditions)
	var changed bool
	if status == nil {
		changed = apimeta.RemoveStatusCondition(&conditions, conditionBodyReady)
	} else {
		want := metav1.Condition{
			Type: conditionBodyReady, Status: metav1.ConditionTrue, Reason: "BodyRunning",
			ObservedGeneration: held.Generation,
		}
		if status.Phase != workspace.PhaseRunning {
			want.Status, want.Reason, want.Message = metav1.ConditionFalse, "BodyNotRunning", status.Reason
			// A connector that started again does not know why until the Bot's process asks: what was said stays.
			before := apimeta.FindStatusCondition(conditions, conditionBodyReady)
			if want.Message == "" && before != nil && before.Status == metav1.ConditionFalse {
				want.Message = before.Message
			}
		}
		changed = apimeta.SetStatusCondition(&conditions, want)
	}
	if !changed {
		return nil
	}
	// The list is one value of a merge patch, so the version it was read at goes with it.
	raw, err := json.Marshal(map[string]any{
		metadataKey: map[string]any{uidKey: uid, "resourceVersion": held.ResourceVersion},
		statusKey:   map[string]any{"conditions": conditions},
	})
	if err != nil {
		return fmt.Errorf("encode the Bot's body condition: %w", err)
	}
	if err := p.Client.Status().Patch(ctx, &held, client.RawPatch(types.MergePatchType, raw)); err != nil {
		return fmt.Errorf("write the body condition of the Bot %s: %w", bot, err)
	}

	return nil
}
