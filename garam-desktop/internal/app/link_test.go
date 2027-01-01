package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
)

const seatAddress = "garam://inbox/seat/acme/0f8e4c2a-1b3d-4e5f-8a9b-0c1d2e3f4a5b"

// window counts what a launch did to the app's window.
type window struct{ raised, told int }

func openedLinks() (*app.Links, *app.LinkService, *window) {
	links, w := &app.Links{}, &window{}
	links.Attach(func() { w.raised++ }, func() { w.told++ })
	return links, app.NewLinkService(links), w
}

func TestLinks_AnAddressRaisesTheWindowAndIsTakenOnce(t *testing.T) {
	links, service, w := openedLinks()

	links.Launched([]string{"garam-desktop", seatAddress})

	assert.Equal(t, window{raised: 1, told: 1}, *w)
	assert.Equal(t, &app.Link{
		Screen: app.LinkSeat, Organization: "acme", Request: "0f8e4c2a-1b3d-4e5f-8a9b-0c1d2e3f4a5b",
	}, service.Take(context.Background()))
	assert.Nil(t, service.Take(context.Background()))
}

func TestLinks_ASlackAddressNamesTheOrganizationAlone(t *testing.T) {
	links, service, w := openedLinks()

	links.Launched([]string{"garam-desktop", "garam://settings/slack/acme"})

	assert.Equal(t, window{raised: 1, told: 1}, *w)
	assert.Equal(t, &app.Link{Screen: app.LinkSlack, Organization: "acme"}, service.Take(context.Background()))
}

func TestLinks_AnAddressOpenedBeforeTheWindowIsHeldForThePage(t *testing.T) {
	links := &app.Links{}

	links.Launched([]string{"garam-desktop", seatAddress})

	taken := app.NewLinkService(links).Take(context.Background())
	assert.Equal(t, "acme", taken.Organization)
}

func TestLinks_OfTwoInARowTheLaterIsTaken(t *testing.T) {
	links, service, w := openedLinks()

	links.Launched([]string{"garam-desktop", "garam://inbox/seat/acme/r1"})
	links.Launched([]string{"garam-desktop", "garam://inbox/seat/other/r2"})

	assert.Equal(t, window{raised: 2, told: 2}, *w)
	assert.Equal(t, &app.Link{Screen: app.LinkSeat, Organization: "other", Request: "r2"},
		service.Take(context.Background()))
}

func TestLinks_ALaunchWithNoArgumentOnlyRaisesTheWindow(t *testing.T) {
	links, service, w := openedLinks()

	links.Launched([]string{"garam-desktop"})

	assert.Equal(t, window{raised: 1}, *w)
	assert.Nil(t, service.Take(context.Background()))
}

func TestLinks_AnyOtherCommandLineDoesNothing(t *testing.T) {
	long := strings.Repeat("a", 64)
	for name, args := range map[string][]string{
		"none":              nil,
		"another scheme":    {"g", "https://inbox/seat/acme/r1"},
		"something before":  {"g", "https://a.example/?u=" + seatAddress},
		"another path":      {"g", "garam://inbox/task/acme/r1"},
		"an action":         {"g", "garam://inbox/seat/acme/r1/accept"},
		"a query":           {"g", "garam://inbox/seat/acme/r1?accept=1"},
		"a fragment":        {"g", "garam://inbox/seat/acme/r1#a"},
		"a trailing slash":  {"g", "garam://inbox/seat/acme/r1/"},
		"no request":        {"g", "garam://inbox/seat/acme"},
		"an empty one":      {"g", "garam://inbox/seat//r1"},
		"dots":              {"g", "garam://inbox/seat/../r1"},
		"an escape":         {"g", "garam://inbox/seat/acme/r%2F1"},
		"a space":           {"g", "garam://inbox/seat/acme/r1 --flag"},
		"a newline":         {"g", "garam://inbox/seat/acme/r1\n"},
		"a shell command":   {"g", "garam://inbox/seat/acme/$(id)"},
		"a long name":       {"g", "garam://inbox/seat/" + long + "/r1"},
		"a long request":    {"g", "garam://inbox/seat/acme/" + long + "a"},
		"settings alone":    {"g", "garam://settings"},
		"another setting":   {"g", "garam://settings/secrets/acme"},
		"Slack of nobody":   {"g", "garam://settings/slack/"},
		"Slack and more":    {"g", "garam://settings/slack/acme/start"},
		"Slack by a query":  {"g", "garam://settings/slack/acme?start=1"},
		"an option before":  {"g", "--flag", seatAddress},
		"an argument after": {"g", seatAddress, "--flag"},
		"an option alone":   {"g", "--flag"},
		"two addresses":     {"g", seatAddress, seatAddress},
	} {
		links, service, w := openedLinks()

		links.Launched(args)

		assert.Equal(t, window{}, *w, name)
		assert.Nil(t, service.Take(context.Background()), name)
		// The same window takes a good one.
		links.Launched([]string{"g", seatAddress})
		assert.Equal(t, window{raised: 1, told: 1}, *w, name)
		assert.NotNil(t, service.Take(context.Background()), name)
	}
}

func TestLinks_AnAppThatFollowsIsToldOfEachLaunchAndOfWhatThePageDidNotTake(t *testing.T) {
	links, service, w := openedLinks()
	links.Launched([]string{"garam-desktop", seatAddress})
	*w = window{}
	var first, second [][]string

	links.Forward(func(args []string) { first = append(first, args) })
	links.Launched([]string{"garam-desktop"})
	links.Forward(func(args []string) { second = append(second, args) })

	assert.Equal(t, [][]string{{"garam-desktop", seatAddress}, {"garam-desktop"}}, first)
	assert.Equal(t, [][]string{{"garam-desktop", seatAddress}}, second, "the first did not come up")
	assert.Equal(t, window{}, *w, "this window is let be")
	assert.NotNil(t, service.Take(context.Background()))
}

func TestLinks_AnAppThatFollowsIsHandedASlackAddressAsItWas(t *testing.T) {
	links, _, _ := openedLinks()
	links.Launched([]string{"garam-desktop", "garam://settings/slack/acme"})
	var told [][]string

	links.Forward(func(args []string) { told = append(told, args) })

	assert.Equal(t, [][]string{{"garam-desktop", "garam://settings/slack/acme"}}, told)
}
