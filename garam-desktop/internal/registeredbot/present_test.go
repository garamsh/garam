package registeredbot_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// telling is a Platform that notes whom each bot told it is here, and
// refuses the bots named in refuse.
type telling struct {
	registeredbot.Platform
	told   []string
	refuse map[string]bool
}

func (p *telling) Present(_ context.Context, org, slug, status string) error {
	p.told = append(p.told, org+"/"+slug+" "+status)
	if p.refuse[slug] {
		return errors.New("refused")
	}
	return nil
}

func TestPresent_OneBotsRefusedReportDoesNotStopTheOthers(t *testing.T) {
	repository := &kept{all: map[string]registeredbot.Registration{
		"r1": {ID: "r1", Organization: "acme", Slug: "one", Name: "One", State: registeredbot.StateActive, Bot: "b1"},
		"r2": {ID: "r2", Organization: "acme", Slug: "two", Name: "Two", State: registeredbot.StateActive, Bot: "b2"},
		"r3": {ID: "r3", Organization: "beta", Slug: "three", Name: "Three", State: registeredbot.StateActive, Bot: "b3"},
		"r4": {ID: "r4", Organization: "acme", Slug: "four", Name: "Four", State: registeredbot.StateActive, Bot: "b4"},
		"r5": {ID: "r5", Organization: "acme", Slug: "five", Name: "Five", State: registeredbot.StateEnded, Bot: "b5"},
		"r6": {ID: "r6", Organization: "acme", Slug: "six", Name: "Six", State: registeredbot.StateRequested},
	}}
	platform := &telling{refuse: map[string]bool{"one": true}}
	service := registeredbot.NewService(repository, platform, nil, noOrganizations{}, time.Now, registeredbot.PC{})

	err := service.Present(t.Context())

	require.Error(t, err, "the refusal is reported")
	assert.Contains(t, err.Error(), `"One"`, "and names the bot it was for")
	assert.NotContains(t, err.Error(), `"Two"`)
	sort.Strings(platform.told)
	assert.Equal(t, []string{
		"acme/four online",
		"acme/one online",
		"acme/two online",
		"beta/three online",
	}, platform.told, "each active bot was told, and no other")
}
