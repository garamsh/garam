package outside

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// Messages reads the hub's messages and their tasks. A
// message.Repository is one.
type Messages interface {
	Message(ctx context.Context, id string) (message.Message, error)
	Task(ctx context.Context, id string) (message.Task, error)
}
