package registeredbot

import (
	"context"
	"errors"
	"log/slog"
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

// listedAtMost is how many pages garam lists under one, with no way to
// read past them.
const listedAtMost = 200

// ErrForgotten is a page written here before that this PC holds no more.
var ErrForgotten = errorx.New(errorx.KindNotFound, "the page was forgotten on this PC")

// ErrPageRefused is a page this PC's store will not take for what it
// holds, so writing it again would be refused again.
var ErrPageRefused = errorx.New(errorx.KindInvalidArgument, "this PC cannot keep the page")

// errListedAgain is a page garam said it deleted and lists all the same.
var errListedAgain = errorx.New(errorx.KindUnavailable, "the organization lists a page it said it deleted")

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
	// Moved says it was written here before, so that it is not written
	// again where this PC holds it no more.
	Moved bool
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
	// Unread says no bot reads these: this PC keeps its bots' memory.
	Unread bool `json:"unread"`
}

// Memories implements Service.
func (s *service) Memories(ctx context.Context, page string) (LeftMemories, error) {
	left, err := s.platform.Memories(ctx, page)
	left.Unread = s.hub.KeepsMemory()
	return left, err
}

// LeftAtGaram implements Service.
func (s *service) LeftAtGaram(bot string) bool {
	_, left := s.atGaram.Load(bot)
	return left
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
		if r.State != StateActive || r.Bot == "" || r.Paused != "" || r.Gone || s.brought[r.ID] {
			continue
		}
		done, err := s.bringMemory(ctx, r)
		if errors.Is(err, ErrBotGone) {
			// What garam holds stays there for the owner.
			s.brought[r.ID] = true
			continue
		}
		if err != nil {
			failed = errors.Join(failed, errorx.Wrap(err, "bring over the memory of "+r.Name))
		}
		s.brought[r.ID] = done
	}
	return failed
}

// bringing is one bot's memory being brought over.
type bringing struct {
	r Registration
	// recorded holds the version each page was written at before.
	recorded map[string]int
	// skip holds the pages not to be written again in this Sync.
	skip map[string]bool
	// again says a later Sync has something left to try.
	again  bool
	failed error

	// gone holds the pages garam said it deleted.
	gone map[string]bool

	// Of one reading of the tree: stays says a page of it is not brought
	// over, full that a list of it came back as long as garam lists,
	// written holds each page to name to
	// garam, a page before those under it, and holds each page with one
	// under it that stays there.
	written []MovedPage
	seen    map[string]bool
	holds   map[string]bool
	stays   bool
	full    bool
}

// bringMemory writes on this PC what garam holds of r's memory and
// tells garam which pages it wrote. It answers whether there is nothing
// left to try until the app starts again. garam lists so many pages
// under one, so it reads again while pages still leave.
func (s *service) bringMemory(ctx context.Context, r Registration) (bool, error) {
	recorded, err := s.repository.MovedMemory(ctx, r.ID)
	if err != nil {
		return false, err
	}
	done := false
	// A turn the bot has in hand read none of this.
	err = s.runs.Apart(ctx, r.Bot, false, func(ctx context.Context) error {
		var err error
		done, err = s.bringAll(ctx, r, recorded)
		return err
	})
	return done, err
}

// bringAll is bringMemory with the pages written before, recorded.
func (s *service) bringAll(ctx context.Context, r Registration, recorded map[string]int) (bool, error) {
	b := &bringing{r: r, recorded: recorded, skip: map[string]bool{}, gone: map[string]bool{}}
	for {
		deleted, err := s.bringOnce(ctx, b)
		// Kept as soon as it is read: a later reading may fail.
		if b.stays || b.full {
			s.atGaram.Store(r.Bot, true)
		}
		if err != nil {
			// A walk that ended says a page is left only where it listed
			// one that this PC was never brought.
			if !errors.Is(err, ErrBotGone) && b.unbrought() {
				s.atGaram.Store(r.Bot, true)
			}
			return false, errors.Join(b.failed, err)
		}
		if deleted == 0 {
			if b.full {
				slog.WarnContext(ctx, "the organization lists no more of a bot's memory, and what is past it stays there",
					"bot", r.Bot, "listed", listedAtMost)
			}
			if !b.stays && !b.full {
				s.atGaram.Delete(r.Bot)
			}
			return !b.again, b.failed
		}
	}
}

// unbrought says a page garam listed in this reading was never written
// on this PC.
func (b *bringing) unbrought() bool {
	for id := range b.seen {
		if _, written := b.recorded[id]; !written {
			return true
		}
	}
	return false
}

// bringOnce reads the tree once and answers how many pages garam
// deleted.
func (s *service) bringOnce(ctx context.Context, b *bringing) (int, error) {
	b.written, b.seen, b.holds, b.stays, b.full = nil, map[string]bool{}, map[string]bool{}, false, false
	top, err := s.listPages(ctx, b, "")
	if err != nil {
		return 0, err
	}
	for _, p := range top {
		stays, err := s.bringPage(ctx, b, p, "", nil)
		if err != nil {
			return 0, err
		}
		b.stays = b.stays || stays
	}
	// A page is kept while one under it is still at garam, so those under
	// go first.
	slices.Reverse(b.written)
	deleted := 0
	for batch := range slices.Chunk(b.written, movedAtOnce) {
		kept, err := s.platform.ForgetMoved(ctx, b.r.Organization, b.r.Slug, batch)
		if err != nil {
			return 0, err
		}
		deleted += len(batch) - len(kept)
		for _, page := range batch {
			if !slices.Contains(kept, page.ID) {
				b.gone[page.ID] = true
			}
		}
		for _, id := range kept {
			b.stays = true
			// One with nothing under it that stays changed since it was
			// read: the next Sync reads it again.
			if !b.holds[id] {
				b.skip[id], b.again = true, true
			}
		}
	}
	return deleted, nil
}

// listPages lists the pages under parent, and notes a list as long as
// garam makes one, which may have left some out.
func (s *service) listPages(ctx context.Context, b *bringing, parent string) ([]MemoryPage, error) {
	pages, err := s.platform.MemoryPages(ctx, b.r.Organization, b.r.Slug, parent)
	if len(pages) >= listedAtMost {
		b.full = true
	}
	return pages, err
}

// bringPage brings p and what is under it, and answers whether any of
// them stays at garam. drawer is the adopted drawer it goes in and above
// the titles between that drawer and p. A page that cannot be written
// stays and the rest goes on; what cannot be read ends the walk.
func (s *service) bringPage(ctx context.Context, b *bringing, p MemoryPage, drawer string, above []string) (bool, error) {
	// Going on would read and delete the same pages with no end.
	if b.gone[p.ID] {
		return false, errListedAgain
	}
	if b.seen[p.ID] {
		return false, nil
	}
	b.seen[p.ID] = true
	under, err := s.listPages(ctx, b, p.ID)
	if err != nil {
		return false, err
	}
	full, err := s.platform.MemoryPage(ctx, b.r.Organization, b.r.Slug, p.ID)
	if err != nil {
		return false, err
	}
	// The tree here holds one drawer under the bot's own: a page at the
	// top with pages under it is that drawer, and those deeper go in it
	// too, named by their path.
	top := drawer == "" && above == nil
	stays := full.Held || b.skip[full.ID]
	if !stays {
		stays, err = s.writeMemory(ctx, b, full, KeptPage{
			ID: full.ID, Under: drawer, Name: strings.Join(append(slices.Clip(above), full.Title), " - "),
			Drawer: top && len(under) > 0, Canvas: full.Canvas, Body: full.Body,
		})
		if err != nil {
			return false, err
		}
	}
	into, names := drawer, append(slices.Clip(above), full.Title)
	if top {
		into, names = full.ID, []string{}
	}
	for _, child := range under {
		left, err := s.bringPage(ctx, b, child, into, names)
		if err != nil {
			return false, err
		}
		if left {
			b.holds[full.ID], stays = true, true
		}
	}
	return stays, nil
}

// writeMemory writes k on this PC, keeps that it did and names the page
// to be deleted at garam. It answers whether the page stays there. A
// failure that is not of the page itself ends the walk, and a later Sync
// tries all of it again.
func (s *service) writeMemory(ctx context.Context, b *bringing, full MemoryPage, k KeptPage) (bool, error) {
	version, before := b.recorded[full.ID]
	k.Moved = before
	moved := MovedPage{ID: full.ID, Version: full.Version}
	err := s.hub.KeepMemory(ctx, b.r.Bot, k)
	switch {
	case err == nil:
		if err := s.repository.KeepMoved(ctx, b.r.ID, moved); err != nil {
			return true, err
		}
		b.recorded[full.ID] = full.Version
		b.written = append(b.written, moved)
		return false, nil
	case errors.Is(err, ErrForgotten):
		// What garam holds is what the bot forgot, unless it changed
		// there since: that the owner has not seen.
		if version != full.Version {
			return true, nil
		}
		b.written = append(b.written, moved)
		return false, nil
	case errors.Is(err, ErrBotGone):
		return true, err
	case errorx.IsKind(err, errorx.KindAborted):
		// Both copies changed, or this PC cannot say it forgot the page:
		// the one at garam stays for the owner.
		return true, nil
	case !errors.Is(err, ErrPageRefused):
		return true, err
	}
	// A page refused twice is left until the app starts again, so
	// that it does not have everything read at every Sync.
	b.skip[full.ID] = true
	if key := b.r.ID + "/" + full.ID; s.unwritten[key] != full.Version {
		s.unwritten[key], b.again = full.Version, true
		b.failed = errors.Join(b.failed, err)
	}
	return true, nil
}
