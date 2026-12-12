package defaultcluster

import (
	"context"

	"github.com/garamsh/garam/connector/internal/declaration"
)

// notAppliedMessage opens the message of every declaration NotApplied
// reports; the wire carries no outcome of its own for one that was not
// tried, and a namespace the connector does not watch is the closest.
const notAppliedMessage = "NotApplied: "

// NotApplied is an Applier that applies nothing and reports each
// declaration with Reason.
type NotApplied struct {
	// Reason says why nothing is applied.
	Reason string
}

var _ Applier = NotApplied{}

// Apply implements Applier.
func (n NotApplied) Apply(_ context.Context, _ Instance,
	change declaration.Change) (declaration.Outcome, error) {
	return declaration.Outcome{Generation: change.Generation,
		Result:  declaration.NamespaceNotWatched,
		Message: notAppliedMessage + n.Reason}, nil
}

// Delete implements Applier.
func (NotApplied) Delete(context.Context, Instance, string) error {
	return nil
}
