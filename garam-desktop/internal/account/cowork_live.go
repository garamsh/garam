package account

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
)

// liveIdle is how long a live stream may say nothing, not even the
// comment line the platform writes on a fixed interval, before it is
// taken as no longer connected.
const liveIdle = 90 * time.Second

// CodeLiveUpdate is the code of an update or a state vector the
// platform refused: the editor takes the node's state again.
const CodeLiveUpdate = "cowork.live_update"

// rejoinDetail ends the detail of the one refusal that taking the node's
// state again answers. The platform names it by no reason, so the detail
// is all that tells it from a body the node may not keep, which would be
// refused again however often the node were joined.
const rejoinDetail = "join again from its state"

// liveRefusal is refusal, coded as CodeLiveUpdate where the push, the
// catch-up or the stream was refused for an update or a state vector
// that joining the node again answers.
func liveRefusal(resp *http.Response, body []byte) error {
	err := refusal(resp, body)
	var said refused
	if resp.StatusCode == http.StatusBadRequest && errors.As(err, &said) && strings.Contains(said.detail, rejoinDetail) {
		return errorx.WrapWithCode(err, CodeLiveUpdate, err.Error(), nil)
	}
	return err
}

// JoinOrgCoworkLive opens a page or a canvas of the organization for
// live editing: its whole Yjs state and the revision it is at.
func (c *Client) JoinOrgCoworkLive(ctx context.Context, org, id string) (document.LiveSync, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.LiveSync{}, err
	}
	resp, err := api.JoinCoworkLiveWithResponse(ctx, org, id)
	if err != nil {
		return document.LiveSync{}, errorx.Wrap(err, "open the node for live editing", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.LiveSync{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return document.LiveSync{Update: resp.JSON200.Update, Revision: resp.JSON200.Revision}, nil
}

// PushOrgCoworkLive sends one Yjs update the editor made and answers
// the revision it was kept at.
func (c *Client) PushOrgCoworkLive(ctx context.Context, org, id string, update []byte) (int64, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return 0, err
	}
	resp, err := api.PushCoworkLiveWithResponse(ctx, org, id, platformsdk.CoworkLiveUpdate{Update: update})
	if err != nil {
		return 0, errorx.Wrap(err, "send the live update", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return 0, liveRefusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Revision, nil
}

// CatchUpOrgCoworkLive answers what the node holds that the editor's
// state vector does not.
func (c *Client) CatchUpOrgCoworkLive(ctx context.Context, org, id string, stateVector []byte) (document.LiveSync, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.LiveSync{}, err
	}
	resp, err := api.CatchUpCoworkLiveWithResponse(ctx, org, id, platformsdk.CoworkLiveVector{StateVector: stateVector})
	if err != nil {
		return document.LiveSync{}, errorx.Wrap(err, "catch up with the node", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.LiveSync{}, liveRefusal(resp.HTTPResponse, resp.Body)
	}
	return document.LiveSync{Update: resp.JSON200.Update, Revision: resp.JSON200.Revision}, nil
}

// CursorOrgCoworkLive tells the node's other readers where the screen
// connection names is in it, or, with no position, that it is gone.
func (c *Client) CursorOrgCoworkLive(ctx context.Context, org, id, connection string, at []byte) error {
	screen, err := uuid.Parse(connection)
	if err != nil {
		return errorx.Wrap(err, "read the screen's ID", errorx.KindInvalidArgument)
	}
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	body := platformsdk.CoworkCursor{Connection: screen}
	if len(at) > 0 {
		body.At = &at
	}
	resp, err := api.PutCoworkCursorWithResponse(ctx, org, id, body)
	if err != nil {
		return errorx.Wrap(err, "send the cursor", errorx.KindUnavailable)
	}
	if resp.StatusCode() != http.StatusNoContent {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}

// FollowOrgCoworkLive reads the updates other editors and bots make to
// a node, handing each to on and each place of another screen to cursor,
// and returns once the stream ends: ctx is
// done, the platform closed it, or it said nothing for liveIdle. connected
// is called when the stream is open, before any update. A stream that
// replays nothing and drops events for a slow reader is made up for by
// the revision on each update and by CatchUpOrgCoworkLive.
func (c *Client) FollowOrgCoworkLive(ctx context.Context, org, id string, connected func(), on func(document.LiveSync), cursor func(document.LiveCursor)) error {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, err := api.StreamCoworkLive(ctx, org, id)
	if err != nil {
		return errorx.Wrap(err, "follow the node's live edits", errorx.KindUnavailable)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return liveRefusal(resp, body)
	}
	connected()
	idle := time.AfterFunc(liveIdle, cancel)
	defer idle.Stop()
	return readLive(resp.Body, func() { idle.Reset(liveIdle) }, on, cursor)
}

// readLive reads server-sent events from r: each `update` event's data
// is a CoworkLiveEvent, and each `cursor` event's a CoworkLiveCursor. alive is called for every line read, comments
// included. It returns nil where r ends.
func readLive(r io.Reader, alive func(), on func(document.LiveSync), cursor func(document.LiveCursor)) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 0, 64<<10), 16<<20)
	var event, data string
	for scan.Scan() {
		alive()
		line := scan.Text()
		switch {
		case line == "":
			if event == "update" && data != "" {
				var e platformsdk.CoworkLiveEvent
				if err := json.Unmarshal([]byte(data), &e); err != nil {
					return errorx.Wrap(err, "read a live update", errorx.KindUnavailable)
				}
				on(document.LiveSync{Update: e.Update, Revision: e.Revision})
			}
			if event == "cursor" && data != "" {
				// A place that cannot be read is no reason to lose the
				// stream the edits come on.
				var e platformsdk.CoworkLiveCursor
				if json.Unmarshal([]byte(data), &e) == nil {
					said := document.LiveCursor{Connection: e.Connection, Person: e.Person, Name: e.Name, Color: e.Color}
					if e.At != nil {
						said.At = *e.At
					}
					cursor(said)
				}
			}
			event, data = "", ""
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
	if err := scan.Err(); err != nil {
		return errorx.Wrap(err, "read the live stream", errorx.KindUnavailable)
	}
	return nil
}
