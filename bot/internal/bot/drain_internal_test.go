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

func TestDrain_KeepsAnotherMessageOfAPolledSourceUntilItIsClear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, source := &Drain{}, make(handed, 2)
		d.Resume("in-hand")
		d.Set(true)
		source <- Message{ID: "another"}
		unheld := make(chan string, 2)
		taken := make(chan string, 1)
		go func() {
			m, _ := d.next(t.Context(), source, func(message string) { unheld <- message })
			taken <- m.ID
		}()
		time.Sleep(resumeWait - time.Second)
		synctest.Wait()
		assert.Empty(t, unheld)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		assert.Equal(t, "in-hand", <-unheld, "the message in hand did not come")
		assert.Empty(t, taken)
		d.Set(false)
		assert.Equal(t, "another", <-taken)
	})
}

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
