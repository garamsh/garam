package bot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// stopHearer is a source whose message a person may stop while it is in hand, and that hears of it at
// once, however long the harness says nothing.
type stopHearer interface {
	// awaitStop waits until the person stopped m or deleted its chat, and reports true. It reports false
	// where it will hear nothing of m, ctx ending among the reasons. now is the clock, and sleep waits between
	// two asks.
	awaitStop(ctx context.Context, m Message, now func() time.Time, sleep func(context.Context, time.Duration) error) bool
}

// hearing is the wait for a stop of the current message.
type hearing struct {
	// stopped is closed once the person stopped it, and done once the wait has ended.
	stopped, done chan struct{}
	cancel        context.CancelFunc
}

// hear starts the wait for a stop of the current message, where its source hears of one and none is under
// way. It lasts until the message is let go, or ctx ends.
func (d *Driver) hear(ctx context.Context) {
	source, ok := d.cfg.Messages.(stopHearer)
	if !ok || d.hearing != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	h := &hearing{stopped: make(chan struct{}), done: make(chan struct{}), cancel: cancel}
	m := *d.current
	go func() {
		defer close(h.done)
		if source.awaitStop(ctx, m, d.cfg.Now, d.cfg.Sleep) {
			close(h.stopped)
		}
	}()
	d.hearing = h
}

// deafen ends the wait for a stop, where one is under way.
func (d *Driver) deafen() {
	if d.hearing == nil {
		return
	}
	d.hearing.cancel()
	<-d.hearing.done
	d.hearing = nil
}

// halt is closed once the person stopped the current message, and nil where nothing waits for that.
func (d *Driver) halt() <-chan struct{} {
	if d.hearing == nil {
		return nil
	}
	return d.hearing.stopped
}

// halted reports whether the person stopped the current message.
func (d *Driver) halted() bool {
	select {
	case <-d.halt():
		return true
	default:
		return false
	}
}

const (
	// watchGap is the least time between an answer of the held request and the next ask, which keeps the
	// asks of a garam that answers at once under its bound of a bot's.
	watchGap = time.Second
	// watchRetryMost is the most a failed ask waits to be made again where garam names no time: a stop is
	// to be heard well within the 30 seconds garam gives it.
	watchRetryMost = 5 * time.Second
	// watchAbsent is how long a garam that has no held request is asked none (ADR 0117 decision 10).
	watchAbsent = time.Hour
)

// awaitStop holds watchBotChatTurn for m's turn, one request after another, until garam says that the
// person stopped it or that it went with its chat's deletion. A turn that went is answered nothing.
func (c *ChatSource) awaitStop(
	ctx context.Context, m Message, now func() time.Time, sleep func(context.Context, time.Duration) error,
) bool {
	c.mu.Lock()
	held, ok := c.held[m.ID]
	absent := now().Before(c.unwatched)
	c.mu.Unlock()
	// A garam of before names no hand-out, and holds no request.
	if !ok || held.handout == "" || absent {
		return false
	}
	route := "/chat/turns/" + url.PathEscape(held.turn) + "/watch"
	watched, retry := false, backoff{}
	for ctx.Err() == nil {
		query := url.Values{"claim_id": {held.handout}}
		if watched {
			query.Set("watched", "true")
		}
		var stands struct {
			Watched *bool `json:"watched"`
			Stop    *bool `json:"stop"`
			Gone    *bool `json:"gone"`
		}
		status, body, err := c.call(ctx, http.MethodGet, route, "?"+query.Encode(), nil)
		switch {
		case err != nil:
		case status == http.StatusOK:
			if json.Unmarshal(body, &stands) != nil || stands.Watched == nil || stands.Stop == nil || stands.Gone == nil {
				err = errors.New("garam did not say how the turn stands")
			}
		case status == http.StatusNotFound:
			c.mu.Lock()
			c.unwatched = now().Add(watchAbsent)
			c.mu.Unlock()
			c.warn("a stop is not heard of while the task runs", chatRefusal(status, body, "held request"))
			return false
		case status == http.StatusBadRequest, status == http.StatusForbidden, status == http.StatusConflict:
			c.warn("a stop of this turn is not heard of", chatRefusal(status, body, "held request"))
			return false
		default:
			err = chatRefusal(status, body, "held request")
		}
		wait := watchGap
		switch {
		case ctx.Err() != nil:
			return false
		case err != nil:
			var later *RetryLater
			if errors.As(err, &later) {
				wait = later.After
			} else {
				wait = min(retry.next(err), watchRetryMost)
			}
			c.warn("whether the turn is stopped is not known; asking again", err)
		case *stands.Gone:
			c.mu.Lock()
			if held, ok := c.held[m.ID]; ok {
				held.gone = true
				c.held[m.ID] = held
			}
			c.mu.Unlock()
			return true
		case *stands.Stop:
			return true
		default:
			watched = *stands.Watched
			retry.reset()
		}
		if sleep(ctx, wait) != nil {
			return false
		}
	}
	return false
}
