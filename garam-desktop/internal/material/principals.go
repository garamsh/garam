package material

import "context"

// Principals says who a participant is to the records.
type Principals interface {
	// Standing answers whether id is a bot and the organization it is
	// registered with, empty for a bot of none. An id that is no
	// participant is no bot.
	Standing(ctx context.Context, id string) (organization string, bot bool, err error)
}

// Authors says who made a document.
type Authors interface {
	// Author answers the participant that created the document id.
	Author(ctx context.Context, id string) (string, error)
}
