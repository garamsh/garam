package bottasks

import (
	"context"
	"slices"
	"sync"
	"time"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

const (
	// knownKept is how long what garam said a bot has in a run stands before it is read again, and unreadKept how
	// long it is taken that it cannot be read.
	knownKept  = time.Minute
	unreadKept = 10 * time.Second
)

// known is what garam said a bot has in one run.
type known[T any] struct {
	run   string
	until time.Time
	has   T
	// unread is whether it could not be read, and was not before in the run.
	unread bool
}

// inRun is what held has in the run of the request ctx is of, by read, and nothing in a request of no run. What is
// read stands in kept, also where it cannot be read again later in the run. what names it in the log.
func inRun[T any](
	ctx context.Context, s *Service, kept map[string]known[T], bot toolproxy.Bot, held Bot, what string, read func() (T, error),
) known[T] {
	run, _ := toolproxy.CallRun(ctx)
	if run == "" {
		return known[T]{}
	}
	s.called(ctx, bot, held.GRN)
	s.mu.Lock()
	had := kept[held.GRN]
	s.mu.Unlock()
	if had.run != run {
		had = known[T]{run: run, unread: true}
	}
	now := s.cfg.Now()
	if now.Before(had.until) {
		return had
	}
	has, err := read()
	if err == nil {
		had = known[T]{run: run, until: now.Add(knownKept), has: has}
	} else {
		s.cfg.Log.WarnContext(ctx, "a bot is not served all it has in its run", "bot", held.GRN, "unread", what, "error", err)
		// From when it was known, as finding out may have taken longer than that.
		had.until = s.cfg.Now().Add(unreadKept)
	}
	s.mu.Lock()
	kept[held.GRN] = had
	s.mu.Unlock()
	return had
}

// runTools is what a bot is served in one run beside the entry's own tools.
type runTools struct {
	connections connected
	email       known[hubtool.EmailBox]
}

// runTools reads both at once, as an engine waits for its tools before it begins.
func (s *Service) runTools(ctx context.Context, bot toolproxy.Bot, held Bot) runTools {
	var (
		has     runTools
		reading sync.WaitGroup
	)
	reading.Go(func() { has.connections = s.connections(ctx, bot, held) })
	reading.Go(func() { has.email = s.email(ctx, bot, held) })
	reading.Wait()
	return has
}

// offeredWith is the entry's tools with those of has after them, cut as garam ADR-0223 decision 5 cuts a list.
func offeredWith(has runTools) []daemon.Tool {
	tools := offered()
	for _, t := range hubtool.EmailTools(has.email.has) {
		tools = append(tools, served(t))
	}
	tools = slices.Concat(tools, connectionsOffered(has.connections))
	return tools[:min(len(tools), daemon.MaxTools)]
}

// notes tell a bot what it may have and is not served.
func (g runTools) notes() []string {
	var notes []string
	if g.connections.unread {
		notes = append(notes, unreadNote)
	}
	if g.email.unread {
		notes = append(notes, emailUnreadNote)
	}
	return notes
}
