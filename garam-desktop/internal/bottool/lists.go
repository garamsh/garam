package bottool

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// Separator joins a connector's identifier and the name of one of its
// tools into the name a bot calls it by. An identifier holds no `_`,
// so the first Separator in a name ends it, and none of the hub's own
// tools holds one: two connectors' tools, or a connector's and the
// hub's, never share a name.
const Separator = "__"

// Given is the connectors each bot is given, by bot, each in identifier
// order.
type Given map[string][]string

// Equal reports whether g and other give each bot the same connectors.
func (g Given) Equal(other Given) bool {
	return maps.EqualFunc(g, other, slices.Equal)
}

// Lists is the tools the hub serves its bots at one moment.
type Lists struct {
	given Given
	// connectors holds the tools of each connector listed, named as a
	// bot calls them.
	connectors map[string][]Tool
	// limited is the bots served the messaging and board tools alone.
	limited map[string]bool
	// reading is the bots listed the hub's GitHub tools, and github those
	// tools.
	reading map[string]bool
	github  []Tool
	// restricted answers the list of one of them as it is when asked.
	restricted func(bot string) []Tool
	unlisted   error
	// workers is the tools for workers, none where the hub serves none.
	workers []Tool
}

// Given answers the connectors each bot was given when l was made.
func (l Lists) Given() Given {
	return l.given
}

// For answers bot's list: the hub's own tools, then the tools of each
// connector it is given, in identifier order. A connector whose tools
// could not be listed adds none.
func (l Lists) For(bot string) []Tool {
	if l.limited[bot] {
		return l.restricted(bot)
	}
	list := slices.Clone(tools)
	if l.reading[bot] {
		list = append(list, l.github...)
	}
	list = append(list, l.workers...)
	for _, id := range l.given[bot] {
		list = append(list, l.connectors[id]...)
	}
	return list
}

// Unlisted answers why the tools of a connector some bot is given could
// not be listed, for each such connector, or nil.
func (l Lists) Unlisted() error {
	return l.unlisted
}

// limited answers the bots served the messaging tools alone. A bot
// whose standing cannot be read is one, and the failure is answered.
func (s *service) limited(ctx context.Context) (map[string]bool, error) {
	all, err := s.participants.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the bots to tell which are restricted: %w", err)
	}
	limited := map[string]bool{}
	var failures []error
	for _, p := range all {
		if p.Kind != participant.KindBot {
			continue
		}
		is, err := s.isRestricted(ctx, p.ID)
		if err != nil {
			failures = append(failures, err)
		}
		if is {
			limited[p.ID] = true
		}
	}
	return limited, errors.Join(failures...)
}

func (s *service) Given(ctx context.Context) (Given, error) {
	all, err := s.connectors.List(ctx)
	if err != nil {
		return nil, err
	}
	return givenOf(all), nil
}

// Lists lists the tools of every connector some bot is given, each from
// its server at once.
func (s *service) Lists(ctx context.Context) (Lists, error) {
	all, err := s.connectors.List(ctx)
	if err != nil {
		return Lists{}, err
	}
	limited, err := s.limited(ctx)
	l := Lists{given: givenOf(all), connectors: map[string][]Tool{}, limited: limited, restricted: s.restrictedList}
	if s.workers != nil {
		l.workers = workerTools
	}
	if err != nil {
		l.unlisted = err
	}
	if s.reads != nil {
		l.github = slices.Clone(githubTools)
	}
	if s.writes != nil {
		l.github = append(l.github, githubWriteTools...)
	}
	if len(l.github) > 0 {
		l.reading = map[string]bool{}
		for _, c := range all {
			if c.Provider != connectors.GitHub.Key {
				continue
			}
			for _, bot := range c.Bots {
				l.reading[bot] = true
			}
		}
	}
	var (
		mu       sync.Mutex
		listing  sync.WaitGroup
		failures []error
	)
	for _, c := range all {
		if !slices.ContainsFunc(c.Bots, func(bot string) bool { return !limited[bot] }) {
			// Given to no bot that may call it.
			continue
		}
		listing.Go(func() {
			offered, err := s.connectors.Tools(ctx, c.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, fmt.Errorf("list the tools of the connector %s: %w", c.ID, err))
				return
			}
			l.connectors[c.ID] = named(c, offered)
		})
	}
	listing.Go(func() { s.resumeConnections(ctx, limited) })
	listing.Wait()
	l.unlisted = errors.Join(append(failures, l.unlisted)...)
	return l, nil
}

// givenOf answers the connectors each of all's principals is given.
func givenOf(all []connectors.Connector) Given {
	given := Given{}
	for _, c := range all {
		for _, bot := range c.Bots {
			given[bot] = append(given[bot], c.ID)
		}
	}
	for _, ids := range given {
		slices.Sort(ids)
	}
	return given
}

// named answers c's tools as a bot reads them: each named after c, and
// described as c's.
func named(c connectors.Connector, offered []connectors.Tool) []Tool {
	listed := make([]Tool, 0, len(offered))
	for _, t := range offered {
		description := fmt.Sprintf("A tool of the connector %s.", c.Name)
		if d := strings.TrimSpace(t.Description); d != "" {
			description += " " + d
		}
		listed = append(listed, Tool{Name: c.ID + Separator + t.Name, Description: description, Schema: t.Schema})
	}
	return listed
}

// connectorTool splits a tool's name into the connector's identifier
// and the name of its tool, where it names one.
func connectorTool(name string) (string, string, bool) {
	id, tool, ok := strings.Cut(name, Separator)
	return id, tool, ok && id != "" && tool != ""
}
