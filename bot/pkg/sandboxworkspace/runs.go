package sandboxworkspace

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const (
	// annotationRuns is the Sandbox annotation that keeps what the connector knows of the runs of the
	// workspace's bot, so that it outlives the connector and goes with the workspace (bot ADR 0153 decision 15).
	annotationRuns = "bot.garam.sh/runs"
	// runsTries bounds how often SetRuns is tried again over another writer's change of the Sandbox.
	runsTries = 5
)

// Runs reads what is kept of the runs of the workspace's bot, empty where nothing is.
func (p *Provider) Runs(ctx context.Context, name v1alpha1.Name) (string, error) {
	sandbox, _, err := p.record(ctx, name)
	if err != nil {
		return "", err
	}

	return sandbox.GetAnnotations()[annotationRuns], nil
}

// SetRuns keeps runs on the workspace in place of was, and answers ErrConflict where that is not what it keeps.
func (p *Provider) SetRuns(ctx context.Context, name v1alpha1.Name, was, runs string) error {
	var err error
	for range runsTries {
		sandbox, _, readErr := p.record(ctx, name)
		if readErr != nil {
			return readErr
		}
		if sandbox.GetAnnotations()[annotationRuns] != was {
			return fmt.Errorf("%w: another wrote the runs of %s", v1alpha1.ErrConflict, name)
		}
		// The version is what keeps two writers apart. Others write the Sandbox too, so their change is read again.
		err = p.mergePatch(ctx, name, map[string]any{"metadata": map[string]any{
			"resourceVersion": sandbox.GetResourceVersion(), "annotations": map[string]any{annotationRuns: runs},
		}})
		if !apierrors.IsConflict(err) {
			return err
		}
	}

	return err
}
