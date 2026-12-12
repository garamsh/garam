package defaultcluster

import (
	"context"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/report"
)

// Applier carries an instance's declarations out and answers what each
// came to. An error is a failure to try at all: the declaration is read
// again, and an outcome is an answer to garam.
type Applier interface {
	// Apply carries one declaration of the instance out.
	Apply(ctx context.Context, instance Instance,
		change declaration.Change) (declaration.Outcome, error)
	// Delete takes back what the declaration id made for the instance.
	Delete(ctx context.Context, instance Instance, id string) error
	// Observe answers what the instance's report carries besides the
	// outcomes: the namespaces the applier acts in and the objects it
	// holds there.
	Observe(ctx context.Context, instance Instance) (Observation, error)
}

// Observation is what an Applier holds for an instance.
type Observation struct {
	// Namespaces are the namespaces the applier acts in for it; none
	// makes the report one of a connector that carries nothing out.
	Namespaces []string
	// Objects are the objects of those namespaces.
	Objects []report.ReportedObject
}
