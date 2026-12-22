package presence

import "context"

// Member is one bot garam is told about.
type Member struct {
	// Name is the bot's name on this PC.
	Name string
	// GRN is what garam knows it by.
	GRN string
	// Registered says GRN names an organization's workspace, which is
	// told what is done for it alone.
	Registered bool
	// Off says the bot is switched off at garam.
	Off bool
}

// Roster lists the bots garam knows of. With an error it answers what
// it could still read.
type Roster interface {
	Members(ctx context.Context) ([]Member, error)
}
