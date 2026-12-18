package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
)

// liveStream is a stream the test ends and feeds.
type liveStream struct {
	app.OrgCoworkLive
	open    chan struct{}
	updates chan document.LiveSync
	end     chan struct{}
	fail    error
}

func (l *liveStream) FollowOrgCoworkLive(ctx context.Context, _, _ string, connected func(), on func(document.LiveSync)) error {
	if l.fail != nil {
		return l.fail
	}
	connected()
	for {
		select {
		case u := <-l.updates:
			on(u)
		case <-l.end:
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

type liveTold struct {
	ended chan struct{}
	named chan app.CoworkLiveNamed
}

func (t *liveTold) emit(event string, data any) {
	switch event {
	case app.CoworkLiveUpdate:
		t.named <- data.(app.CoworkLiveNamed)
	case app.CoworkLiveEnded:
		t.ended <- struct{}{}
	}
}

func TestOrgCoworkLiveService_FollowTellsThePageEachUpdateUnderItsOwnName(t *testing.T) {
	stream := &liveStream{updates: make(chan document.LiveSync)}
	tell := &liveTold{named: make(chan app.CoworkLiveNamed, 1), ended: make(chan struct{}, 4)}
	s := app.NewOrgCoworkLiveService(stream, tell.emit)

	require.NoError(t, s.Follow(t.Context(), "acme", "p", "f1"))
	stream.updates <- document.LiveSync{Update: []byte{1}, Revision: 5}

	assert.Equal(t, app.CoworkLiveNamed{Follow: "f1", Update: []byte{1}, Revision: 5}, <-tell.named)
	require.Error(t, s.Follow(t.Context(), "acme", "p", "f1"), "a name open is not taken twice")
	s.Unfollow("f1")
	select {
	case <-tell.ended:
		t.Fatal("a stream the page closed is not liveTold as ended")
	default:
	}
}

func TestOrgCoworkLiveService_FollowRefusedBeforeItOpensTellsNothing(t *testing.T) {
	stream := &liveStream{fail: errors.New("refused")}
	tell := &liveTold{named: make(chan app.CoworkLiveNamed, 1), ended: make(chan struct{}, 4)}
	s := app.NewOrgCoworkLiveService(stream, tell.emit)

	require.Error(t, s.Follow(t.Context(), "acme", "p", "f1"))
	stream.fail = nil
	require.NoError(t, s.Follow(t.Context(), "acme", "p", "f1"), "a refused name is free again")
	s.Unfollow("f1")
}

func TestOrgCoworkLiveService_FollowTellsThePageWhenTheStreamEnds(t *testing.T) {
	stream := &liveStream{updates: make(chan document.LiveSync), end: make(chan struct{})}
	tell := &liveTold{named: make(chan app.CoworkLiveNamed, 1), ended: make(chan struct{}, 4)}
	s := app.NewOrgCoworkLiveService(stream, tell.emit)
	require.NoError(t, s.Follow(t.Context(), "acme", "p", "f1"))

	close(stream.end)

	<-tell.ended
	require.NoError(t, s.Follow(t.Context(), "acme", "p", "f1"), "an ended name is free again")
}
