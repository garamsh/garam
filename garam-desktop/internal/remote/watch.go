package remote

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

const (
	// openFor is how long a view.open and a chat.open hold, and gatherFor
	// how long changes are gathered before they are sent (Section 10.4).
	openFor   = 60 * time.Second
	gatherFor = 500 * time.Millisecond
)

// watched is what a device has on its screen: the lists, or the chat
// with a bot.
type watched struct {
	folder string
	device format.Hash
	bot    string
}

// watch is what a device was last sent of what it watches.
type watch struct {
	until time.Time
	// seen is the hub's last change that was looked at.
	seen int64
	// view is the digest of the lists.
	view []byte
	// chat is the chat's ID, after the change its items were sent up to,
	// and works those in hand as they were sent.
	chat  string
	after int64
	works []byte
	// steps are those of each work that the device was given.
	steps map[string]givenSteps
}

// watching holds a watch for another minute and wakes the sending. change is
// held.
func (s *service) watching(of watched) *watch {
	w := s.watches[of]
	if w == nil {
		w = &watch{steps: map[string]givenSteps{}}
		s.watches[of] = w
	}
	w.until = s.now().Add(openFor)
	select {
	case s.opened <- struct{}{}:
	default:
	}
	return w
}

func (s *service) openView(ctx context.Context, h *heard, id format.RandomID) error {
	// Read first: what changes from here on is sent after the answer.
	seen, err := s.lastChange(ctx)
	if err != nil {
		return err
	}
	of := watched{folder: h.d.Folder, device: h.from.ID()}
	digest, err := s.view(ctx, h, &id, nil)
	if err != nil {
		return err
	}
	w := s.watching(of)
	w.seen, w.view = seen, digest
	return nil
}

func (s *service) openChat(ctx context.Context, h *heard, id format.RandomID) error {
	seen, err := s.lastChange(ctx)
	if err != nil {
		return err
	}
	page, bot, err := s.page(ctx, h, id)
	if err != nil {
		return err
	}
	works, err := json.Marshal(page.Works)
	if err != nil {
		return err
	}
	w := s.watching(watched{folder: h.d.Folder, device: h.from.ID(), bot: bot})
	w.chat, w.after, w.works, w.seen = page.Chat, page.Change, works, seen
	if page.More {
		w.seen = -1
	}
	return nil
}

// lastChange says nothing of any bot, so that it is asked beside serve.
func (s *service) lastChange(ctx context.Context) (int64, error) { return s.hub.LastChange(ctx) }

// keepSending sends the devices what changed of what they watch, for as
// long as one of them watches.
func (s *service) keepSending(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.opened:
		}
		every := time.NewTicker(gatherFor)
		for watching := true; watching; {
			select {
			case <-ctx.Done():
				every.Stop()
				return
			case <-every.C:
			}
			var err error
			if watching, err = s.sendChanges(ctx); err != nil && ctx.Err() == nil {
				s.log.InfoContext(ctx, "a device was not sent what changed", "err", err)
			}
		}
		every.Stop()
	}
}

// sendChanges sends once, and says whether a device still watches.
func (s *service) sendChanges(ctx context.Context) (watching bool, err error) {
	s.change.Lock()
	defer s.change.Unlock()
	now := s.now()
	for of, w := range s.watches {
		if !now.Before(w.until) {
			delete(s.watches, of)
		}
	}
	if len(s.watches) == 0 {
		return false, nil
	}
	s.mu.Lock()
	connected := s.connected
	s.mu.Unlock()
	if !connected || !s.settled {
		return true, nil
	}
	d, err := s.active(ctx)
	if none(err) || errors.Is(err, ErrStopped) {
		clear(s.watches)
		return false, nil
	}
	if err != nil {
		return true, err
	}
	seen, err := s.lastChange(ctx)
	if err != nil {
		return true, err
	}
	var failed error
	for of, w := range s.watches {
		if w.seen == seen {
			continue
		}
		from, listed := d.list.Reachable(of.device)
		if !listed || of.folder != d.Folder {
			delete(s.watches, of)
			continue
		}
		h := &heard{d: d, from: from, took: Took{Now: now.UnixMilli()}}
		more, err := s.sendOne(ctx, h, of, w)
		switch {
		case errors.Is(err, ErrNoBot), errors.Is(err, errLimit):
			delete(s.watches, of)
			continue
		case err != nil:
			// Looked at again at the next change, or as the device asks.
			failed = errors.Join(failed, err)
		}
		if !more {
			w.seen = seen
		}
	}
	return len(s.watches) > 0, failed
}

// sendOne sends what changed of one watch, and says whether there is
// more of it.
func (s *service) sendOne(ctx context.Context, h *heard, of watched, w *watch) (more bool, err error) {
	if of.bot == "" {
		digest, err := s.view(ctx, h, nil, w.view)
		if err == nil {
			w.view = digest
		}
		return false, err
	}
	v, err := s.serve(ctx, h.d)
	if err != nil {
		return false, err
	}
	if err := v.has(of.bot); err != nil {
		return false, err
	}
	// A bot that was hidden and is shown again has another chat.
	if v.names.Chat[of.bot] != w.chat {
		return false, ErrNoBot
	}
	page, messages, err := s.pageOf(ctx, h, v, of.bot, format.ChatGetData{Chat: w.chat, After: &w.after})
	if err != nil {
		return false, err
	}
	works, err := json.Marshal(page.Works)
	if err != nil {
		return false, err
	}
	if len(page.Items) == 0 && len(page.Gone) == 0 && string(works) == string(w.works) {
		w.after = page.Change
		return page.More, nil
	}
	if err := s.gave(ctx, h, messages); err != nil {
		return false, err
	}
	if err := s.say(ctx, h.d, of.device, format.SayChatPage, nil, page); err != nil {
		return false, err
	}
	w.after, w.works = page.Change, works
	return page.More, nil
}
