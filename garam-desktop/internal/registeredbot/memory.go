package registeredbot

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// A registered bot's memory is kept on its PC (ADR-0394 decision 9).
// What garam held of it before is brought over with the bot's token and
// deleted there page by page, each only after it is written here and
// only at the version written.

// movedAtOnce is how many pages garam takes in one call that says they
// were brought over.
const movedAtOnce = 100

// MemoryPage is a page of a bot's memory as garam keeps it. A list
// answers it without its body.
type MemoryPage struct {
	ID    string
	Title string
	Body  string
	// Canvas says the body is a canvas and not markdown.
	Canvas  bool
	Version int
	// Held says the page holds more than a title and a body, a file or
	// values, so it stays at garam.
	Held bool
}

// MovedPage is a page brought to this PC at the version written.
type MovedPage struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// KeptPage is a page of a bot's memory to be written on this PC, under
// the identifier it has at garam.
type KeptPage struct {
	ID string
	// Under is the drawer it goes in, empty for the bot's own.
	Under  string
	Name   string
	Drawer bool
	Canvas bool
	Body   string
}

// LeftMemory is a page garam still keeps of the memory of one of the
// owner's bots.
type LeftMemory struct {
	ID           string    `json:"id"`
	Organization string    `json:"organization"`
	Bot          string    `json:"bot"`
	Path         []string  `json:"path"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	ChangedAt    time.Time `json:"changedAt"`
}

// LeftMemories is one read of them; Next reads on, empty at the end.
type LeftMemories struct {
	Pages []LeftMemory `json:"pages"`
	Next  string       `json:"next"`
}

// Memories implements Service.
func (s *service) Memories(ctx context.Context, page string) (LeftMemories, error) {
	return s.platform.Memories(ctx, page)
}

// DeleteMemory implements Service.
func (s *service) DeleteMemory(ctx context.Context, id string) error {
	return s.platform.DeleteMemory(ctx, id)
}

// bringMemories brings over the memory of each bot this PC carries for.
// The caller holds the turn.
func (s *service) bringMemories(ctx context.Context) error {
	if !s.hub.KeepsMemory() {
		return nil
	}
	all, err := s.repository.List(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range all {
		if r.State != StateActive || r.Bot == "" || r.Paused != "" || s.brought[r.ID] {
			continue
		}
		done, err := s.bringMemory(ctx, r)
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, "bring over the memory of "+r.Name))
			continue
		}
		s.brought[r.ID] = done
	}
	return failed
}

// bringing is one bot's memory being brought over.
type bringing struct {
	r Registration
	// written holds each page written here, a page before those under
	// it.
	written []MovedPage
	seen    map[string]bool
	// stayed counts the pages left at garam.
	stayed int
	failed error
}

// bringMemory writes on this PC what garam holds of r's memory and
// tells garam which pages it wrote. It answers whether there is nothing
// left to try until the app starts again: a page changed while it was
// brought over is read again by the next Sync.
func (s *service) bringMemory(ctx context.Context, r Registration) (bool, error) {
	b := &bringing{r: r, seen: map[string]bool{}}
	top, err := s.platform.MemoryPages(ctx, r.Organization, r.Slug, "")
	if err != nil {
		return false, err
	}
	for _, p := range top {
		if err := s.bringPage(ctx, b, p, "", nil); err != nil {
			return false, errors.Join(b.failed, err)
		}
	}
	// A page is kept while one under it is still at garam, so those under
	// go first.
	slices.Reverse(b.written)
	changed := 0
	for batch := range slices.Chunk(b.written, movedAtOnce) {
		kept, err := s.platform.ForgetMoved(ctx, r.Organization, r.Slug, batch)
		if err != nil {
			return false, errors.Join(b.failed, err)
		}
		changed += len(kept)
	}
	return b.failed == nil && (changed == 0 || b.stayed > 0), b.failed
}

// bringPage brings p and what is under it. drawer is the adopted
// drawer it goes in and above the titles between that drawer and p. A
// page that cannot be written stays at garam and the rest goes on; what
// cannot be read ends the walk.
func (s *service) bringPage(ctx context.Context, b *bringing, p MemoryPage, drawer string, above []string) error {
	if b.seen[p.ID] {
		return nil
	}
	b.seen[p.ID] = true
	under, err := s.platform.MemoryPages(ctx, b.r.Organization, b.r.Slug, p.ID)
	if err != nil {
		return err
	}
	full, err := s.platform.MemoryPage(ctx, b.r.Organization, b.r.Slug, p.ID)
	if err != nil {
		return err
	}
	// The tree here holds one drawer under the bot's own: a page at the
	// top with pages under it is that drawer, and those deeper go in it
	// too, named by their path.
	top := drawer == "" && above == nil
	if full.Held {
		b.stayed++
	} else {
		err := s.hub.KeepMemory(ctx, b.r.Bot, KeptPage{
			ID: full.ID, Under: drawer, Name: strings.Join(append(slices.Clip(above), full.Title), " - "),
			Drawer: top && len(under) > 0, Canvas: full.Canvas, Body: full.Body,
		})
		switch {
		case err == nil:
			b.written = append(b.written, MovedPage{ID: full.ID, Version: full.Version})
		case errorx.IsKind(err, errorx.KindAborted):
			// Both copies changed: the one at garam stays for the owner.
			b.stayed++
		default:
			b.stayed++
			b.failed = errors.Join(b.failed, err)
		}
	}
	into, names := drawer, append(slices.Clip(above), full.Title)
	if top {
		into, names = full.ID, []string{}
	}
	for _, child := range under {
		if err := s.bringPage(ctx, b, child, into, names); err != nil {
			return err
		}
	}
	return nil
}
