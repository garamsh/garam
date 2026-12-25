package registeredbot_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
)

// remembering is a Platform that holds a bot's memory and deletes what
// it is told was brought over, where the version still is the one
// named.
type remembering struct {
	organization
	pages  map[string]registeredbot.MemoryPage
	under  map[string][]string
	forgot []registeredbot.MovedPage
	// lost fails the next call that says what was brought over.
	lost bool
	// listed counts the lists read, and batches the pages of each call
	// that says what was brought over.
	listed  int
	batches []int
	// down fails every list after reads of them.
	down  error
	reads int
}

func (r *remembering) MemoryPages(_ context.Context, _, _, parent string) ([]registeredbot.MemoryPage, error) {
	r.listed++
	if r.down != nil && r.listed > r.reads {
		return nil, r.down
	}
	var out []registeredbot.MemoryPage
	for _, id := range r.under[parent] {
		if len(out) == 200 {
			break
		}
		if p, ok := r.pages[id]; ok {
			p.Body = ""
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *remembering) MemoryPage(_ context.Context, _, _, id string) (registeredbot.MemoryPage, error) {
	return r.pages[id], nil
}

func (r *remembering) ForgetMoved(_ context.Context, _, _ string, moved []registeredbot.MovedPage) ([]string, error) {
	if r.lost {
		r.lost = false
		return nil, errors.New("no answer")
	}
	r.forgot = append(r.forgot, moved...)
	r.batches = append(r.batches, len(moved))
	var kept []string
	for _, m := range moved {
		holds := slices.ContainsFunc(r.under[m.ID], func(id string) bool {
			_, ok := r.pages[id]
			return ok
		})
		if r.pages[m.ID].Version != m.Version || holds {
			kept = append(kept, m.ID)
			continue
		}
		delete(r.pages, m.ID)
	}
	return kept, nil
}

func (r *remembering) Memories(context.Context, string) (registeredbot.LeftMemories, error) {
	return registeredbot.LeftMemories{}, nil
}

// writes is a Hub that notes each page written, and calls during as it
// writes.
type writes struct {
	steps
	pages  map[string]registeredbot.KeptPage
	refuse map[string]error
	during func(id string)
	// forgotten holds the pages this PC holds no more, and written
	// counts the writes of each.
	forgotten map[string]bool
	written   map[string]int
}

func (w *writes) KeepsMemory() bool { return true }

func (w *writes) KeepMemory(_ context.Context, _ string, p registeredbot.KeptPage) error {
	if err := w.refuse[p.ID]; err != nil {
		return err
	}
	if w.forgotten[p.ID] && p.Moved {
		return registeredbot.ErrForgotten
	}
	w.written[p.ID]++
	w.pages[p.ID] = p
	if w.during != nil {
		w.during(p.ID)
	}
	return nil
}

func memory() *remembering {
	page := func(id, title string) registeredbot.MemoryPage {
		return registeredbot.MemoryPage{ID: id, Title: title, Body: "body of " + title, Version: 1}
	}
	return &remembering{
		organization: organization{state: registeredbot.StateActive},
		pages: map[string]registeredbot.MemoryPage{
			"a": page("a", "Work"), "b": page("b", "Repo"), "c": page("c", "Branches"), "d": page("d", "Owner"),
		},
		under: map[string][]string{"": {"a", "d"}, "a": {"b"}, "b": {"c"}},
	}
}

func scout() registeredbot.Registration {
	return registeredbot.Registration{
		ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout",
		State: registeredbot.StateActive, Bot: "b1", Isolation: "isolated",
	}
}

func newWrites() *writes {
	return &writes{
		pages: map[string]registeredbot.KeptPage{}, refuse: map[string]error{},
		forgotten: map[string]bool{}, written: map[string]int{},
	}
}

func bringer(t *testing.T, platform *remembering) (registeredbot.Service, *writes) {
	t.Helper()
	repository := &kept{all: map[string]registeredbot.Registration{"r1": scout()}}
	w := newWrites()
	return registeredbot.NewService(repository, platform, w, noOrganizations{}, time.Now, registeredbot.PC{}), w
}

func TestSync_BringsTheMemoryOverAndForgetsItDeepestFirst(t *testing.T) {
	platform := memory()
	service, w := bringer(t, platform)

	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, platform.pages, "garam keeps none of it")
	assert.Equal(t, registeredbot.KeptPage{ID: "a", Name: "Work", Drawer: true, Body: "body of Work"}, w.pages["a"])
	assert.Equal(t, registeredbot.KeptPage{ID: "b", Under: "a", Name: "Repo", Body: "body of Repo"}, w.pages["b"])
	assert.Equal(t, registeredbot.KeptPage{ID: "c", Under: "a", Name: "Repo - Branches", Body: "body of Branches"}, w.pages["c"])
	assert.False(t, w.pages["d"].Drawer)
	var order []string
	for _, m := range platform.forgot {
		order = append(order, m.ID)
	}
	assert.Equal(t, []string{"d", "c", "b", "a"}, order)
}

func TestSync_ReadsAgainAPageThatChangedWhileItWasBroughtOver(t *testing.T) {
	platform := memory()
	service, w := bringer(t, platform)
	w.during = func(id string) {
		if id == "d" && platform.pages["d"].Version == 1 {
			p := platform.pages["d"]
			p.Body, p.Version = "newer", 2
			platform.pages["d"] = p
		}
	}

	require.NoError(t, service.Sync(t.Context()))
	assert.Contains(t, platform.pages, "d", "what changed is not deleted")

	require.NoError(t, service.Sync(t.Context()))
	assert.NotContains(t, platform.pages, "d")
	assert.Equal(t, "newer", w.pages["d"].Body)
}

func TestSync_KeepsAtGaramWhatThisPCCouldNotWrite(t *testing.T) {
	platform := memory()
	held := platform.pages["d"]
	held.Held = true
	platform.pages["d"] = held
	service, w := bringer(t, platform)
	w.refuse["b"] = errorx.New(errorx.KindAborted, "both changed")
	w.refuse["c"] = errors.New("the disk is full")

	require.Error(t, service.Sync(t.Context()))

	assert.Contains(t, platform.pages, "b")
	assert.Contains(t, platform.pages, "c")
	assert.Contains(t, platform.pages, "d")
	assert.NotContains(t, w.pages, "d")
}

func TestSync_WritesAgainAfterTheAnswerWasLost(t *testing.T) {
	platform := memory()
	platform.lost = true
	service, _ := bringer(t, platform)

	require.Error(t, service.Sync(t.Context()))
	assert.Len(t, platform.pages, 4)

	require.NoError(t, service.Sync(t.Context()))
	assert.Empty(t, platform.pages)
}

func TestSync_DoesNotWriteAgainWhatTheBotForgotBeforeGaramHeard(t *testing.T) {
	platform := memory()
	platform.lost = true
	service, w := bringer(t, platform)
	require.Error(t, service.Sync(t.Context()))
	w.forgotten["d"] = true

	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, 1, w.written["d"], "it is written once")
	assert.Equal(t, 2, w.written["b"], "what the PC still holds is written over")
	assert.Empty(t, platform.pages, "garam is told of the forgotten one too")
}

func TestSync_KeepsAtGaramAForgottenPageThatChangedThereSince(t *testing.T) {
	platform := memory()
	platform.lost = true
	service, w := bringer(t, platform)
	require.Error(t, service.Sync(t.Context()))
	w.forgotten["d"] = true
	changed := platform.pages["d"]
	changed.Body, changed.Version = "newer", 2
	platform.pages["d"] = changed

	require.NoError(t, service.Sync(t.Context()))

	assert.Contains(t, platform.pages, "d")
	assert.Equal(t, 1, w.written["d"])
}

func TestSync_ReadsPastTheFirstTwoHundredAndNamesAHundredAtOnce(t *testing.T) {
	platform := memory()
	platform.pages, platform.under = map[string]registeredbot.MemoryPage{}, map[string][]string{}
	for i := range 250 {
		id := fmt.Sprintf("p%03d", i)
		platform.pages[id] = registeredbot.MemoryPage{ID: id, Title: id, Version: 1}
		platform.under[""] = append(platform.under[""], id)
	}
	service, w := bringer(t, platform)

	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, platform.pages)
	assert.Len(t, w.pages, 250)
	assert.Equal(t, []int{100, 100, 50}, platform.batches)
}

// A page that stays does not have a changed one beside it taken for
// read.
func TestSync_ReadsAChangedPageAgainWhereAnotherStays(t *testing.T) {
	platform := memory()
	held := platform.pages["c"]
	held.Held = true
	platform.pages["c"] = held
	service, w := bringer(t, platform)
	w.during = func(id string) {
		if id == "d" && platform.pages["d"].Version == 1 {
			p := platform.pages["d"]
			p.Body, p.Version = "newer", 2
			platform.pages["d"] = p
		}
	}

	require.NoError(t, service.Sync(t.Context()))
	require.Contains(t, platform.pages, "d")
	require.NoError(t, service.Sync(t.Context()))

	assert.NotContains(t, platform.pages, "d")
	assert.Contains(t, platform.pages, "c")
}

func TestSync_ReadsNoMoreOnceAllThatCanMoveHas(t *testing.T) {
	platform := memory()
	held := platform.pages["c"]
	held.Held = true
	platform.pages["c"] = held
	service, _ := bringer(t, platform)
	require.NoError(t, service.Sync(t.Context()))
	read := platform.listed

	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, read, platform.listed)
}

func TestSync_LeavesAPageThatFailsTwice(t *testing.T) {
	platform := memory()
	service, w := bringer(t, platform)
	w.refuse["d"] = errors.Join(registeredbot.ErrPageRefused, errors.New("too large"))
	require.Error(t, service.Sync(t.Context()))
	require.NoError(t, service.Sync(t.Context()), "the second failure is not told again")
	read := platform.listed

	require.NoError(t, service.Sync(t.Context()))

	assert.Equal(t, read, platform.listed)
	assert.Contains(t, platform.pages, "d")
}

func TestSync_BringsNothingToABotThatIsStoppedGoneOrDeleted(t *testing.T) {
	for name, change := range map[string]func(*registeredbot.Registration, *writes){
		"stopped": func(r *registeredbot.Registration, _ *writes) { r.Paused = registeredbot.PausedDeveloperMode },
		"deleted": func(r *registeredbot.Registration, _ *writes) { r.Gone = true },
		"not on this PC": func(_ *registeredbot.Registration, w *writes) {
			w.refuse["a"] = registeredbot.ErrBotGone
		},
	} {
		t.Run(name, func(t *testing.T) {
			platform, w, r := memory(), newWrites(), scout()
			change(&r, w)
			repository := &kept{all: map[string]registeredbot.Registration{"r1": r}}
			service := registeredbot.NewService(repository, platform, w, noOrganizations{}, time.Now, registeredbot.PC{})

			// The stopped one stays stopped: its organization is not asked.
			err := service.Sync(t.Context())
			if name == "not on this PC" {
				require.NoError(t, err, "a bot that is gone is no failure")
			}

			assert.Len(t, platform.pages, 4)
			assert.Empty(t, platform.forgot)
			assert.Empty(t, w.pages)
		})
	}
}

func TestSync_TriesAgainAtEverySyncWhatFailsForNoFaultOfThePage(t *testing.T) {
	platform := memory()
	service, w := bringer(t, platform)
	w.refuse["a"] = errors.New("the daemon did not answer")
	require.Error(t, service.Sync(t.Context()))
	require.Error(t, service.Sync(t.Context()))
	assert.Len(t, platform.pages, 4)

	delete(w.refuse, "a")
	require.NoError(t, service.Sync(t.Context()))

	assert.Empty(t, platform.pages)
}

// lingering says it deleted what it is told to and lists it all the same.
type lingering struct{ *remembering }

func (l lingering) ForgetMoved(context.Context, string, string, []registeredbot.MovedPage) ([]string, error) {
	return nil, nil
}

func TestSync_StopsWhereAPageSaidToBeDeletedIsListedAgain(t *testing.T) {
	platform := lingering{memory()}
	repository := &kept{all: map[string]registeredbot.Registration{"r1": scout()}}
	service := registeredbot.NewService(repository, platform, newWrites(), noOrganizations{}, time.Now, registeredbot.PC{})

	require.Error(t, service.Sync(t.Context()))

	assert.Equal(t, 6, platform.listed, "the tree once, then the list that shows a page again")
}

func TestLeftAtGaram_SaysWhereSomeOfABotsMemoryWasNotBrought(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*remembering)
		left   bool
	}{
		"all of it moved": {change: func(*remembering) {}},
		"one stays": {left: true, change: func(p *remembering) {
			held := p.pages["c"]
			held.Held = true
			p.pages["c"] = held
		}},
		"more than garam lists": {left: true, change: func(p *remembering) {
			p.pages, p.under = map[string]registeredbot.MemoryPage{}, map[string][]string{}
			for i := range 201 {
				id := fmt.Sprintf("p%03d", i)
				p.pages[id] = registeredbot.MemoryPage{ID: id, Title: id, Version: 1, Held: i < 200}
				p.under[""] = append(p.under[""], id)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			platform := memory()
			c.change(platform)
			service, _ := bringer(t, platform)

			require.NoError(t, service.Sync(t.Context()))

			assert.Equal(t, c.left, service.LeftAtGaram("b1"))
			read, err := service.Memories(t.Context(), "")
			require.NoError(t, err)
			assert.True(t, read.Unread)
		})
	}
}

func TestLeftAtGaram_SaysNothingOfMemoryItNeverListed(t *testing.T) {
	for name, c := range map[string]struct {
		reads int
		left  bool
	}{
		"garam unreachable":             {reads: 0},
		"unreachable under a page read": {reads: 1, left: true},
	} {
		t.Run(name, func(t *testing.T) {
			platform := memory()
			platform.down, platform.reads = errors.New("no route"), c.reads
			service, _ := bringer(t, platform)

			require.Error(t, service.Sync(t.Context()))

			assert.Equal(t, c.left, service.LeftAtGaram("b1"))
		})
	}
}
