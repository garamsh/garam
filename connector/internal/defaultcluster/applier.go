package defaultcluster

import (
	"context"

	"github.com/garamsh/garam/connector/internal/declaration"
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
}
