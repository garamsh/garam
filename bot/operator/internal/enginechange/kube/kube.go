// Package kube keeps the engine change domain's records on the workspaces' Sandboxes, and its word in the Bots'
// statuses, over a Kubernetes API server.
package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

// Runs keeps a text of the runs on each workspace. The agent-sandbox provider is one.
type Runs interface {
	Runs(ctx context.Context, name workspace.Name) (string, error)
	SetRuns(ctx context.Context, name workspace.Name, was, runs string) error
}

// Records keeps the records through Runs.
type Records struct{ Runs Runs }

var _ enginechange.Records = Records{}

// Record implements enginechange.Records.
func (r Records) Record(ctx context.Context, name string) (string, bool, error) {
	text, err := r.Runs.Runs(ctx, workspace.Name(name))
	if errors.Is(err, workspace.ErrNotFound) {
		return "", false, nil
	}

	return text, err == nil, err
}

// SetRecord implements enginechange.Records.
func (r Records) SetRecord(ctx context.Context, name, was, text string) error {
	return r.Runs.SetRuns(ctx, workspace.Name(name), was, text)
}

// Words reads Bots live and writes their statuses through Client, which has no cache.
type Words struct{ Client client.Client }

var _ enginechange.Words = Words{}

// Live implements enginechange.Words.
func (w Words) Live(ctx context.Context, bot enginechange.Bot) (enginechange.Live, error) {
	held, err := w.read(ctx, bot)
	if err != nil {
		return enginechange.Live{}, err
	}
	live := enginechange.Live{
		Engine: held.Spec.Agent.Harness, Generation: held.Generation, Observed: held.Status.ObservedGeneration,
		Version: held.ResourceVersion, Now: enginechange.Now(held.Annotations),
	}
	if word := apimeta.FindStatusCondition(held.Status.Conditions, enginechange.ConditionReady); word != nil {
		if live.Waiting = enginechange.Waiting(held.Status.Conditions); live.Waiting == "" {
			live.Word, live.WordAt = word.Message, word.ObservedGeneration
		}
	}

	return live, nil
}

// SetWord implements enginechange.Words. It leaves the other conditions as they are.
func (w Words) SetWord(ctx context.Context, bot enginechange.Bot, read enginechange.Live, engine string) error {
	return w.write(ctx, bot, read, func(held *botv1.Bot) []metav1.Condition {
		return enginechange.WithWord(held.Status.Conditions, held.Generation, engine)
	})
}

// SetWaiting implements enginechange.Words. It leaves the other conditions as they are.
func (w Words) SetWaiting(ctx context.Context, bot enginechange.Bot, read enginechange.Live, what string) error {
	return w.write(ctx, bot, read, func(held *botv1.Bot) []metav1.Condition {
		return enginechange.WithWaiting(held.Status.Conditions, held.Generation, what)
	})
}

func (w Words) write(
	ctx context.Context, bot enginechange.Bot, read enginechange.Live, conditions func(*botv1.Bot) []metav1.Condition,
) error {
	held, err := w.read(ctx, bot)
	if err != nil {
		return err
	}
	if held.ResourceVersion != read.Version {
		return fmt.Errorf("the Bot %s/%s has changed since it was read", bot.Namespace, bot.Name)
	}
	// The list is one value of a merge patch, so the others' conditions ride with it, and the patch holds the
	// version they were read at.
	raw, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"uid": bot.UID, "resourceVersion": held.ResourceVersion},
		"status":   map[string]any{"conditions": conditions(held)},
	})
	if err != nil {
		return fmt.Errorf("encode the Bot's conditions: %w", err)
	}
	if err := w.Client.Status().Patch(ctx, held, client.RawPatch(types.MergePatchType, raw)); err != nil {
		return fmt.Errorf("write the word for the engine of the Bot %s/%s: %w", bot.Namespace, bot.Name, err)
	}

	return nil
}

func (w Words) read(ctx context.Context, bot enginechange.Bot) (*botv1.Bot, error) {
	held := &botv1.Bot{}
	if err := w.Client.Get(ctx, client.ObjectKey{Namespace: bot.Namespace, Name: bot.Name}, held); err != nil {
		return nil, fmt.Errorf("read the Bot %s/%s: %w", bot.Namespace, bot.Name, err)
	}
	if string(held.UID) != bot.UID {
		return nil, fmt.Errorf("the Bot %s/%s was made again", bot.Namespace, bot.Name)
	}

	return held, nil
}
