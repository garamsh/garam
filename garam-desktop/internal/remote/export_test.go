package remote

import (
	"context"
	"time"

	format "github.com/garamsh/garam/lib/remote"
)

// SealTo has s seal a word to a device, without a caller that looks
// first whether it may.
func SealTo(ctx context.Context, s Service, to format.Hash, word format.Word) error {
	return within(ctx, s, func(s *service, d device) error {
		now := s.now().UnixMilli()
		return s.send(ctx, d, to, format.Head{Class: format.ClassLive, Number: 1 << 20, At: now, Until: now + liveFor.Milliseconds()}, word)
	})
}

// OpenOf is SealTo for an envelope that came.
func OpenOf(ctx context.Context, s Service, e format.Envelope) error {
	return within(ctx, s, func(s *service, d device) error {
		_, refused, err := s.open(ctx, d, e)
		if err != nil {
			return err
		}
		return refused
	})
}

func within(ctx context.Context, of Service, do func(*service, device) error) error {
	s := of.(*service)
	s.change.Lock()
	defer s.change.Unlock()
	d, err := s.load(ctx)
	if err != nil {
		return err
	}
	return do(s, d)
}

// Stands is stands as text.
func Stands(spans []Span, place int64, at time.Time, now int64) string {
	is, line := stands(spans, place, at, now)
	switch is {
	case standsShown:
		return "shown"
	case standsHere:
		return line
	}
	return "later"
}

// MadeShown is madeShown.
var MadeShown = madeShown
