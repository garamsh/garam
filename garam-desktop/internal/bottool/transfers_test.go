package bottool_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/githubread"
)

// slowly holds a fetch and a push until they are released or cut.
type slowly struct {
	writing
	release chan struct{}
	ran     chan error
}

func (s *slowly) Fetch(ctx context.Context, bot string, f githubread.Fetch) (githubread.Fetched, error) {
	if err := s.hold(ctx); err != nil {
		return githubread.Fetched{}, err
	}
	return s.writing.Fetch(ctx, bot, f)
}

func (s *slowly) Push(ctx context.Context, bot string, p githubread.Push) (githubread.Pushed, error) {
	if err := s.hold(ctx); err != nil {
		return githubread.Pushed{}, err
	}
	return s.writing.Push(ctx, bot, p)
}

func (s *slowly) hold(ctx context.Context) error {
	var err error
	select {
	case <-s.release:
	case <-ctx.Done():
		err = ctx.Err()
	}
	s.ran <- err
	return err
}

// ended is how the transfer that was held ended.
func (s *slowly) ended(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.ran:
		return err
	case <-time.After(5 * time.Second):
		require.FailNow(t, "no transfer ended")
		return nil
	}
}

func slowService() (bottool.Service, *slowly) {
	github := &slowly{release: make(chan struct{}), ran: make(chan error, 4)}
	kept := &messages{handles: ownersWords(), given: map[string][]string{"mira": {"github"}}}
	return writingService(kept, &writing{}, bottool.WithGitHubWrites(github)), github
}

func TestCall_ATransferOutlastsTheTimeOfACall(t *testing.T) {
	for name, call_ := range map[string]bottool.Call{
		"a fetch": call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`),
		"a push":  call(bottool.PushBranch, `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`),
	} {
		t.Run(name, func(t *testing.T) {
			s, github := slowService()
			// No time is left but what the answer takes to arrive.
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			first := s.Call(ctx, call_)
			cancel()
			again, stop := context.WithTimeout(t.Context(), time.Second)
			defer stop()
			second := s.Call(again, call_)
			close(github.release)
			require.NoError(t, github.ended(t))
			third := s.Call(t.Context(), call_)

			assert.True(t, first.Failed)
			assert.True(t, second.Failed)
			assert.Contains(t, second.Text, "still going on")
			succeeded(t, third)
			assert.Len(t, github.made, 1, "the calls waited for the one transfer")
		})
	}
}

func TestCall_ATransferOfACancelledCallIsStopped(t *testing.T) {
	s, github := slowService()
	ctx, cancel := context.WithCancel(t.Context())
	cancelled := make(chan bottool.Answer)
	go func() {
		cancelled <- s.Call(ctx, call(bottool.PushBranch, `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`))
	}()
	time.Sleep(50 * time.Millisecond)

	cancel()

	assert.True(t, (<-cancelled).Failed)
	assert.ErrorIs(t, github.ended(t), context.Canceled)
}

func TestCall_TheEndOfATurnStopsItsTransfers(t *testing.T) {
	for name, asked := range map[string]bottool.Call{
		"a fetch": call(bottool.FetchBranches, `{"repository":"o/r","folder":"r","branches":["dev"]}`),
		"a push":  call(bottool.PushBranch, `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`),
	} {
		for how, end := range map[string]func(bottool.Service){
			"the turn over": func(s bottool.Service) { s.EndTransfers("t1") },
			"garam closing": bottool.Service.Close,
		} {
			t.Run(name+", "+how, func(t *testing.T) {
				s, github := slowService()
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				require.True(t, s.Call(ctx, asked).Failed)
				s.EndTransfers("another turn")
				require.Empty(t, github.ran, "another turn's end stops nothing")

				end(s)

				// It came back before the end of the turn did.
				require.Len(t, github.ran, 1)
				assert.ErrorIs(t, github.ended(t), context.Canceled)
				assert.Empty(t, github.made)
			})
		}
	}
}

func TestCall_NoTransferBeginsForATurnAskedToStop(t *testing.T) {
	github := &slowly{release: make(chan struct{}), ran: make(chan error, 4)}
	close(github.release)
	kept := &messages{handles: ownersWords(), given: map[string][]string{"mira": {"github"}}, stopAsked: true}
	s := writingService(kept, &writing{}, bottool.WithGitHubWrites(github))

	answer := s.Call(t.Context(), call(bottool.PushBranch, `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "being stopped")
	assert.Empty(t, github.made)
}

func TestCall_NoTransferBeginsOnceClosed(t *testing.T) {
	s, github := slowService()
	close(github.release)
	s.Close()

	answer := s.Call(t.Context(), call(bottool.PushBranch, `{"repository":"o/r","folder":"r","branch":"h","commit":"c"}`))

	assert.True(t, answer.Failed)
	assert.Contains(t, answer.Text, "garam is closing")
	assert.Empty(t, github.made)
}
