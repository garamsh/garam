package engine

import "context"

// KeylessModels says which models of opencode's need no key.
type KeylessModels interface {
	// List asks the installed opencode, given no key and no login, for
	// the models it can run, each as opencode/<name>.
	List(ctx context.Context) ([]string, error)
}
