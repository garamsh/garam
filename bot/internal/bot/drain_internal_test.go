package bot

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// handed is a source that hands out what the test sends.
type handed chan Message

func (h handed) Next(ctx context.Context) (Message, error) {
	select {
	case m := <-h:
		return m, nil
	case <-ctx.Done():
		return Message{}, ctx.Err()
	}
}

func (handed) Done(context.Context, Message, agent.Outcome) error { return nil }

func TestDrain_GivesTheMessageInHandAndGivesUpOneThatDoesNotCome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for name, comes := range map[string]bool{"it comes": true, "it does not": false} {
			d, source := &Drain{}, make(handed, 1)
			d.Resume("in-hand")
			d.Set(true)
			unheld := make(chan string, 2)
			taken := make(chan string, 1)
			ctx, cancel := context.WithCancel(t.Context())
			go func() {
				m, _ := d.next(ctx, source, func(message string) { unheld <- message })
				taken <- m.ID
			}()
			time.Sleep(time.Minute)
			if comes {
				source <- Message{ID: "in-hand"}
				assert.Equal(t, "in-hand", <-taken, name)
			}
			time.Sleep(resumeWait)
			synctest.Wait()
			if !comes {
				assert.Equal(t, "in-hand", <-unheld, name)
				source <- Message{ID: "another"}
				synctest.Wait()
				assert.Empty(t, taken, "it drains still")
			}
			cancel()
			synctest.Wait()
		}
	})
}

// leasing hands out as garam does: the oldest message first, but for one that another process was given a
// moment ago, and what it gave the caller before again.
type leasing struct {
	messages []string
	// theirs is when each message of another process is free.
	theirs map[string]time.Time
	given  map[string]int
}

func (l *leasing) Next(ctx context.Context) (Message, error) {
	for {
		for _, id := range l.messages {
			if l.given[id] < 3 && !time.Now().Before(l.theirs[id]) {
				l.given[id]++
				return Message{ID: id}, nil
			}
		}
		select {
		case <-time.After(250 * time.Millisecond):
		case <-ctx.Done():
			return Message{}, ctx.Err()
		}
	}
}

func (*leasing) Done(context.Context, Message, agent.Outcome) error { return nil }

func TestDrain_TakesTheMessageInHandThatAnotherProcessHeldAMomentAgo(t *testing.T) {
	lease := func(ids ...string) *leasing {
		return &leasing{messages: ids, theirs: map[string]time.Time{"in-hand": time.Now().Add(30 * time.Second)}, given: map[string]int{}}
	}
	synctest.Test(t, func(t *testing.T) {
		d, source := &Drain{}, lease("in-hand", "another")
		d.Resume("in-hand")
		d.Set(true)
		began := time.Now()
		m, err := d.next(t.Context(), source, func(string) { t.Error("it is given up") })
		assert.NoError(t, err)
		assert.Equal(t, "in-hand", m.ID)
		assert.Less(t, time.Since(began), time.Minute)
		assert.Equal(t, 1, source.given["another"])
	})
	t.Run("it does not come", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d, source := &Drain{}, lease("another")
			d.Resume("in-hand")
			d.Set(true)
			unheld := make(chan string, 2)
			taken := make(chan string, 1)
			go func() {
				m, _ := d.next(t.Context(), source, func(message string) { unheld <- message })
				taken <- m.ID
			}()
			time.Sleep(resumeWait + time.Second)
			synctest.Wait()
			assert.Equal(t, "in-hand", <-unheld)
			assert.Equal(t, 2, source.given["another"], "one of the three times is left")
			d.Set(false)
			assert.Equal(t, "another", <-taken)
			assert.Equal(t, 2, source.given["another"], "it was kept")
		})
	})
}
