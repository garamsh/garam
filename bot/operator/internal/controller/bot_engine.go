package controller

import (
	"context"
	"fmt"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/manifest"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// bodyBotFileName is the Bot file of a Bot whose engine is the body. It is beside the other engines' in the
// ConfigMap, so a container of the Pod before that starts again during a change reads its own engine's.
const bodyBotFileName = "bot-body.yaml"

// botFileNameOf is the name of a Bot file of engine in its ConfigMap.
func (r *BotReconciler) botFileNameOf(engine string) string {
	if r.Bodies != nil && engine == enginechange.Body {
		return bodyBotFileName
	}
	return botFileName
}

// asRun is bot as its process is to run it: as it is declared, and as it was last run while the declaration
// changes the engine to or from the body and the connector has not said that it may (bot ADR 0153 decision 14).
func (r *BotReconciler) asRun(ctx context.Context, bot *botv1.Bot) (*botv1.Bot, error) {
	if r.Bodies == nil || len(bot.Spec.Workspaces) == 0 {
		// Without a workspace no engine runs, and none has a run to end.
		return bot, nil
	}
	set := &appsv1.StatefulSet{}
	err := r.Bodies.Get(ctx, client.ObjectKeyFromObject(bot), set)
	switch {
	case apierrors.IsNotFound(err):
		return bot, nil
	case err != nil:
		return nil, fmt.Errorf("read the Bot's StatefulSet: %w", err)
	case !metav1.IsControlledBy(set, bot):
		return bot, nil
	}
	engine := set.Spec.Template.Annotations[enginechange.AnnotationEngine]
	held, err := r.heldBot(ctx, bot, engine)
	if err != nil {
		return nil, err
	}
	if engine == "" && held != nil {
		// A StatefulSet of before the bodies were turned on names none.
		engine = held.Spec.Agent.Harness
	}
	if engine == "" || !enginechange.Waits(engine, bot.Spec.Agent.Harness) {
		return bot, nil
	}
	ready, err := r.engineReady(ctx, bot)
	if err != nil || ready {
		return bot, err
	}
	if held == nil || held.Spec.Agent.Harness != engine {
		held = bot.DeepCopy()
		held.Spec.Agent.Harness, held.Generation = engine, bot.Status.ObservedGeneration
	}
	return held, nil
}

// engineNote is what the Running condition adds of the engine of bot while ran is run in its place: that its change
// waits, that it waits for good while the first workspace changes with it, and that it declares the body without the
// workspace it runs beside (bot ADR 0153 decisions 2, 14 and 20).
func (r *BotReconciler) engineNote(bot, ran *botv1.Bot) string {
	from, to := ran.Spec.Agent.Harness, bot.Spec.Agent.Harness
	switch {
	case r.Bodies != nil && to == enginechange.Body && len(bot.Spec.Workspaces) == 0:
		return " The harness " + to + " is unsupported here: it runs beside the bot's workspace, and the Bot declares none."
	case from == to:
		return ""
	case firstWorkspaceOf(ran) != firstWorkspaceOf(bot):
		return fmt.Sprintf(" The engine of the bot's process is still %s, and does not change to %s while the Bot changes its first "+
			"workspace too. Change the two one after the other: declare the workspace before again, and the new one once the "+
			"engine has changed.", from, to)
	}
	if waiting := enginechange.Waiting(bot.Status.Conditions); waiting != "" {
		return " " + waiting
	}
	return fmt.Sprintf(" The engine of the bot's process is still %s. It changes to %s, with the rest of the declaration, once "+
		"the bot is between two runs. Where that takes long, see \"A bot on Adam's body\" in the operator's README.", from, to)
}

// firstWorkspaceOf is the name of the workspace the engine of bot works in, and empty where it declares none.
func firstWorkspaceOf(bot *botv1.Bot) string {
	if len(bot.Spec.Workspaces) == 0 {
		return ""
	}
	return bot.Spec.Workspaces[0].Name
}

// heldBot is the Bot in the Bot file its process on engine runs, and nil where there is none that can be read.
func (r *BotReconciler) heldBot(ctx context.Context, bot *botv1.Bot, engine string) (*botv1.Bot, error) {
	files := &corev1.ConfigMap{}
	err := r.Bodies.Get(ctx, client.ObjectKey{Namespace: bot.Namespace, Name: botFileConfigMapName(bot)}, files)
	switch {
	case apierrors.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the Bot file: %w", err)
	}
	object, err := manifest.Parse([]byte(files.Data[r.botFileNameOf(engine)]))
	if err != nil {
		return nil, nil
	}
	held, _ := object.(*botv1.Bot)
	return held, nil
}

// engineReady is whether the connector said that bot may change to the engine it declares. It is read again from
// the API server, since a word of an earlier declaration may still be in the cache.
func (r *BotReconciler) engineReady(ctx context.Context, bot *botv1.Bot) (bool, error) {
	if !enginechange.Ready(bot.Status.Conditions, bot.Generation, bot.Spec.Agent.Harness) {
		return false, nil
	}
	live := &botv1.Bot{}
	if err := r.Bodies.Get(ctx, client.ObjectKeyFromObject(bot), live); err != nil {
		return false, fmt.Errorf("read the Bot again: %w", err)
	}
	return live.UID == bot.UID && live.Generation == bot.Generation &&
		enginechange.Ready(live.Status.Conditions, live.Generation, bot.Spec.Agent.Harness), nil
}
