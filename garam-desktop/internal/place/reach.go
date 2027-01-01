package place

import (
	"context"
	"net"
	"sync/atomic"
)

// Dial connects to a daemon.
type Dial func(ctx context.Context) (net.Conn, error)

var reached atomic.Pointer[Dial]

// Reach has every call of the process dial its daemon by dial, in place
// of the socket T-2 names: the daemon runs elsewhere, as in garam's
// Linux (ADR-0477). A nil dial has the socket T-2 names again.
func Reach(dial Dial) {
	if dial == nil {
		reached.Store(nil)
		return
	}
	reached.Store(&dial)
}
