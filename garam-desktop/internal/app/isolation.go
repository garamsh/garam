package app

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// IsolationState is how a bot's isolation reads on its status. It is
// shown and never refuses anything (garam#2481, comment 7654545498,
// points 2 and 6).
type IsolationState string

// The states of a BotIsolation.
const (
	// IsolationIsolated is a bot in a microVM of its own.
	IsolationIsolated IsolationState = "isolated"
	// IsolationAsIs is a bot on this PC as it is, with what the PC
	// cannot close listed in Isolation.Gaps.
	IsolationAsIs IsolationState = "asIs"
	// IsolationUnknown is a bot whose isolation the daemon cannot vouch
	// for, or that the hub does not hold.
	IsolationUnknown IsolationState = "unknown"
)

// BotIsolation is the isolation of one bot, as the page shows it.
type BotIsolation struct {
	State     IsolationState  `json:"state"`
	Isolation place.Isolation `json:"isolation"`
}

// MixedOrganizations is the organizations whose material a bot has
// handled.
type MixedOrganizations struct {
	// Count is how many organizations that is.
	Count int `json:"count"`
	// Mixed says the bot has handled material of more than one, which
	// the page tells and nothing refuses.
	Mixed bool `json:"mixed"`
}

// BotStatusService is what a bot's status shows beside its state: the
// isolation of its workspace and a mix of organizations' material.
type BotStatusService struct {
	client       *place.Client
	participants participant.Service
	board        bottool.Board
	material     material.Service
	// apart reads the orders, which no turn of the bot asks for.
	apart bottool.Apart
}

// NewBotStatusService returns the service over the place, the hub's
// participants, the board its orders are read from, the organizations of
// what it handled and what has the board read in a run of its own.
func NewBotStatusService(
	client *place.Client, participants participant.Service, board bottool.Board, handled material.Service,
	apart bottool.Apart,
) *BotStatusService {
	return &BotStatusService{client: client, participants: participants, board: board, material: handled, apart: apart}
}

// Isolation answers the isolation of the bot's workspace: the kind it
// names, or else the PC's default, with what the daemon says of itself.
// A daemon that cannot be read leaves the host sandbox's developer mode
// unknown, which is an answer and no error.
func (s *BotStatusService) Isolation(ctx context.Context, bot string) (BotIsolation, error) {
	one, err := s.participants.Resolve(ctx, bot)
	if err != nil {
		return BotIsolation{}, err
	}
	kind := one.WorkspaceKind
	if kind == "" {
		if kind, err = s.participants.WorkspaceDefault(ctx); err != nil {
			return BotIsolation{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, listWait)
	defer cancel()
	daemon, err := s.client.Daemon(ctx)
	if err != nil {
		daemon = place.DaemonStatus{}
	}
	is := place.IsolationOf(place.WorkspaceKind(kind), daemon, one.ID)
	state := IsolationAsIs
	switch {
	case is.Isolated && !s.runnable(ctx, kind):
		// A microVM the PC cannot be shown to run is not vouched for.
		is.Isolated = false
		state = IsolationUnknown
	case is.Isolated:
		state = IsolationIsolated
	case slices.Contains(is.Gaps, place.GapUnknown):
		state = IsolationUnknown
	}
	return BotIsolation{State: state, Isolation: is}, nil
}

// runnable is whether the PC says it can run kind now; a PC that does
// not say is read as not.
func (s *BotStatusService) runnable(ctx context.Context, kind participant.WorkspaceKind) bool {
	kinds, err := s.participants.WorkspaceKinds(ctx)
	if err != nil {
		return false
	}
	for _, k := range kinds {
		if k.Kind == kind {
			return k.Ready
		}
	}
	return false
}

// Mixed answers how many organizations' material the bot has handled:
// those whose products it ordered from and got a result back, and
// those of the mail, chat messages and documents it handled.
func (s *BotStatusService) Mixed(ctx context.Context, bot string) (MixedOrganizations, error) {
	var orders []bottool.Order
	err := s.apart(ctx, bot, false, func(ctx context.Context) error {
		var err error
		orders, err = s.board.Orders(ctx, bot)
		return err
	})
	if err != nil && !errors.Is(err, registeredbot.ErrNotRegistered) {
		// A bot that is none of an organization's placed none there.
		return MixedOrganizations{}, err
	}
	seen := map[string]bool{}
	for _, o := range orders {
		if o.State == "delivered" && o.Maker != "" {
			seen[o.Maker] = true
		}
	}
	handled, err := s.material.Organizations(ctx, bot)
	if err != nil {
		return MixedOrganizations{}, err
	}
	for _, org := range handled {
		seen[org] = true
	}
	return MixedOrganizations{Count: len(seen), Mixed: len(seen) > 1}, nil
}
