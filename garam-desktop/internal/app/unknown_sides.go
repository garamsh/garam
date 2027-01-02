package app

import (
	"context"
	"errors"
	"slices"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// SideRecords answers the names of the side Bots one of the app's records
// has, as the workers' do. A side Bot that none of them names is unknown.
type SideRecords func(ctx context.Context) ([]string, error)

// ChatSides is the SideRecords of the chats: the Bot of each further
// chat of each bot of the place.
func ChatSides(
	bots func(ctx context.Context) ([]place.Bot, error),
	chats func(ctx context.Context, bot string) ([]message.Chat, error),
) SideRecords {
	return func(ctx context.Context) ([]string, error) {
		held, err := bots(ctx)
		if err != nil {
			return nil, err
		}
		var names []string
		for _, bot := range held {
			of, err := chats(ctx, bot.Name)
			if err != nil {
				return nil, err
			}
			for _, c := range of {
				// A first chat has none: the bot runs it.
				if c.SideBot != "" {
					names = append(names, c.SideBot)
				}
			}
		}
		return names, nil
	}
}

// sideDaemon is what is asked of the daemon about side Bots.
type sideDaemon interface {
	Sides(ctx context.Context) ([]place.Side, error)
	Describe(ctx context.Context, name string) (place.Described, error)
	StopSide(ctx context.Context, name string) (place.Described, error)
	DeleteSideWith(ctx context.Context, name string, removal place.FolderRemoval) error
}

// ErrSideKnown is a side Bot that a record of the app has, which is
// stopped and deleted with what it is of.
var ErrSideKnown = errorx.NewWithCode(errorx.KindFailedPrecondition, "side.known",
	"this bot is one the app knows", nil)

// UnknownSide is a Bot of the place that works for one of the owner's
// and that no record of the app has.
type UnknownSide struct {
	Name string `json:"name"`
	// Bot is the one it works for.
	Bot     string `json:"bot"`
	Running bool   `json:"running"`
}

// UnknownSideService shows the owner the side Bots the app has no record
// of, such as those a lost or put back database leaves, and stops and
// deletes them.
type UnknownSideService struct {
	daemon  sideDaemon
	records []SideRecords
}

// NewUnknownSideService returns the service over daemon. records are all
// that name a side Bot of a worker or of a chat.
func NewUnknownSideService(daemon sideDaemon, records ...SideRecords) *UnknownSideService {
	return &UnknownSideService{daemon: daemon, records: records}
}

// UnknownSides answers them, by name. An errand's Bot is none of them:
// its errand removes it.
func (s *UnknownSideService) UnknownSides(ctx context.Context) ([]UnknownSide, error) {
	sides, err := s.unknown(ctx)
	if err != nil {
		return nil, err
	}
	out := []UnknownSide{}
	for _, side := range sides {
		bot, err := s.daemon.Describe(ctx, side.Name)
		if errors.Is(err, place.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, UnknownSide{Name: side.Name, Bot: side.Of, Running: !bot.Stopped})
	}
	return out, nil
}

// StopUnknownSide stops the unknown side Bot name at once. Its files
// stay.
func (s *UnknownSideService) StopUnknownSide(ctx context.Context, name string) error {
	if err := s.mustBeUnknown(ctx, name); err != nil {
		return err
	}
	_, err := s.daemon.StopSide(ctx, name)
	return err
}

// DeleteUnknownSide deletes the unknown side Bot name, its folders to the
// trash, or for good where permanent says so.
func (s *UnknownSideService) DeleteUnknownSide(ctx context.Context, name string, permanent bool) (LeftAnswer, error) {
	if err := s.mustBeUnknown(ctx, name); err != nil {
		return LeftAnswer{}, err
	}
	err := s.daemon.DeleteSideWith(ctx, name, place.FolderRemoval{Permanent: permanent, Conversations: true})
	switch {
	case errors.Is(err, place.ErrTrashUnavailable):
		return LeftAnswer{TrashUnavailable: true}, nil
	case errors.Is(err, place.ErrFolderMounted):
		return LeftAnswer{Mounted: true}, nil
	}
	return LeftAnswer{}, err
}

// unknown reads the daemon before the records: a record is kept before
// its Bot is made.
func (s *UnknownSideService) unknown(ctx context.Context) ([]place.Side, error) {
	sides, err := s.daemon.Sides(ctx)
	if err != nil {
		return nil, err
	}
	var known []string
	for _, records := range s.records {
		names, err := records(ctx)
		if err != nil {
			return nil, err
		}
		known = append(known, names...)
	}
	return slices.DeleteFunc(sides, func(side place.Side) bool {
		return side.Kind == place.SideErrand || slices.Contains(known, side.Name)
	}), nil
}

func (s *UnknownSideService) mustBeUnknown(ctx context.Context, name string) error {
	sides, err := s.unknown(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(sides, func(side place.Side) bool { return side.Name == name }) {
		return ErrSideKnown
	}
	return nil
}
