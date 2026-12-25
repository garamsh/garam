package registeredbot_test

import (
	"context"
	"errors"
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
}

func (r *remembering) MemoryPages(_ context.Context, _, _, parent string) ([]registeredbot.MemoryPage, error) {
	var out []registeredbot.MemoryPage
	for _, id := range r.under[parent] {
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
	var kept []string
	for _, m := range moved {
		if r.pages[m.ID].Version != m.Version {
			kept = append(kept, m.ID)
			continue
		}
		delete(r.pages, m.ID)
	}
	return kept, nil
}

// writes is a Hub that notes each page written, and calls during as it
// writes.
type writes struct {
	steps
	pages  map[string]registeredbot.KeptPage
	refuse map[string]error
	during func(id string)
}

func (w *writes) KeepsMemory() bool { return true }

func (w *writes) KeepMemory(_ context.Context, _ string, p registeredbot.KeptPage) error {
	if err := w.refuse[p.ID]; err != nil {
		return err
	}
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

func bringer(t *testing.T, platform *remembering) (registeredbot.Service, *writes) {
	t.Helper()
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "reg-1", Name: "Scout", State: registeredbot.StateActive, Bot: "b1", Isolation: "isolated"},
	}}
	w := &writes{pages: map[string]registeredbot.KeptPage{}, refuse: map[string]error{}}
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
