package defaultcluster_test

import (
	"context"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
)

// notAppliedMessage opens the message of every declaration NotApplied
// reports; the wire carries no outcome of its own for one that was not
// tried, and a namespace the connector does not watch is the closest.
const notAppliedMessage = "NotApplied: "

// NotApplied is a test Applier that applies nothing and reports each
// declaration with Reason.
type NotApplied struct {
	// Reason says why nothing is applied.
	Reason string
}

var _ defaultcluster.Applier = NotApplied{}

// Apply implements Applier.
func (n NotApplied) Apply(_ context.Context, _ defaultcluster.Instance,
	change declaration.Change) (declaration.Outcome, error) {
	return declaration.Outcome{Generation: change.Generation,
		Result:  declaration.NamespaceNotWatched,
		Message: notAppliedMessage + n.Reason}, nil
}

// Delete implements Applier.
func (NotApplied) Delete(context.Context, defaultcluster.Instance, string) error {
	return nil
}

// Observe implements Applier.
func (NotApplied) Observe(context.Context, defaultcluster.Instance) (defaultcluster.Observation, error) {
	return defaultcluster.Observation{}, nil
}
