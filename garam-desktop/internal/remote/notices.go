package remote

import (
	"context"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

// SendApproved is a send that a browser had go.
type SendApproved struct {
	// Browser is what the browser is called, and Device its ID, by which
	// the person removes it.
	Browser string
	Device  format.Hash
	// Bot and Recipient are the names of whose send it was and to whom.
	Bot, Recipient string
	At             time.Time
}

// Notices tells the person at this PC. It tells whatever garam keeps of
// which notifications they want, since garam could else silence it.
type Notices interface {
	SendApproved(ctx context.Context, a SendApproved) error
}
