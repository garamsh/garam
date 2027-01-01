package bodyadapter

import "context"

// Computer is the body's computer, as far as the adapter reaches it itself.
type Computer interface {
	// EndProcesses ends every process of the computer but its first, and answers an error that names
	// what is left, nil once nothing is.
	EndProcesses(ctx context.Context) error
}
