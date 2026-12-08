package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/coder/websocket"

	"github.com/garamsh/garam/cowork/internal/platform"
	"github.com/garamsh/garam/lib/errorx"
)

// SocketRecheck is how often an open WebSocket's caller is asked
// again (ADR-0139). A refusal closes the connection
// within this and one request's timeout.
const SocketRecheck = 30 * time.Second

// Close codes a client reads in the range RFC 6455 leaves to
// applications, each the HTTP status its upgrade would now be answered
// (cowork-web/src/lib/socket-close.ts).
const (
	closeSignedOut websocket.StatusCode = 4401
	closeNoAccess  websocket.StatusCode = 4403
)

// errWritableChanged ends a sync connection whose cowork:page.write
// answer moved. The client reconnects, and the upgrade decides again.
var errWritableChanged = errorx.New(errorx.KindFailedPrecondition, "api: the connection's write access changed")

// recheckSocket runs recheck every s.recheck until ctx ends, and closes
// conn on a refusal. Each round first asks the platform whether c's
// credential still stands, which the policy service cannot say.
// Anything else decides nothing, so a platform or a policy service that
// cannot be reached leaves the connection as it stands.
func (s *Server) recheckSocket(ctx context.Context, conn *websocket.Conn, c platform.Caller, recheck func(context.Context) error) {
	ticker := time.NewTicker(s.recheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		_, err := s.platform.Identify(ctx, c.Credential)
		if err == nil {
			err = recheck(ctx)
		}
		switch {
		case err == nil, ctx.Err() != nil:
		case refuses(err):
			// Closing the connection, rather than ending ctx, is what
			// reaches the client with this code: a read whose ctx ends
			// drops the connection with no close frame.
			closeFor(conn, err)
			return
		default:
			slog.WarnContext(ctx, "cowork: socket re-check failed", slog.String("error", err.Error()))
		}
	}
}

// refuses reports whether a re-check's error is an answer that ends
// the connection, rather than a failure to get one.
func refuses(err error) bool {
	switch errorx.KindOf(err) {
	case errorx.KindUnauthenticated, errorx.KindPermissionDenied, errorx.KindNotFound, errorx.KindFailedPrecondition:
		return true
	}
	return false
}

// pageRecheck is one sync connection's re-check: reading the page,
// whose reader list narrows the platform's answer, and writing it as
// the connection does. The upgrade asks the same two, so a caller
// taken off a `mine` document's owner-and-attendees list, or denied
// writing, loses the connection the same way.
func (s *Server) pageRecheck(c platform.Caller, org, id string, writable bool) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, err := s.pages.Get(ctx, c, org, id); err != nil {
			return err
		}
		allowed, err := s.platform.Allowed(ctx, c, org, []platform.Check{platform.OnPage(platform.ActionPageWrite, id).AsProbe()})
		if err != nil {
			return err
		}
		if allowed[0] != writable {
			return errWritableChanged
		}
		return nil
	}
}
