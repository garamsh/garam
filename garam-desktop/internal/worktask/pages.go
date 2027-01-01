package worktask

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// Pages reads the personal pages a task links.
// bottool.PersonalCowork is it.
type Pages interface {
	Node(ctx context.Context, who, id string) (document.Node, error)
}
