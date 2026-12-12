package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func faulty(name string, fault place.Fault, reason string) place.Bot {
	since := time.Date(2026, 12, 5, 14, 2, 0, 0, time.Local)
	return place.Bot{Name: name, Fault: fault, Available: &place.Availability{Status: "False", Reason: reason, Since: since}}
}

// notified runs a Notifier over reads, a nil read failing, and answers
// what it sent.
func notified(t *testing.T, reads ...[]place.Bot) []app.Notification {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sent []app.Notification
	next := 0
	list := func(context.Context) ([]place.Bot, error) {
		bots := reads[next]
		next++
		if bots == nil {
			return nil, errors.New("down")
		}
		return bots, nil
	}
	send := func(n app.Notification) error { sent = append(sent, n); return nil }
	sleep := func(context.Context, time.Duration) error {
		if next == len(reads) {
			cancel()
		}
		return ctx.Err()
	}
	app.NewNotifier(list, send, sleep, nil).Run(ctx, func(err error) { t.Error(err) })
	return sent
}

func TestNotifier_TellsEachFaultOnce(t *testing.T) {
	fine := []place.Bot{{Name: "tester"}, {Name: "builder"}}
	broken := []place.Bot{
		faulty("tester", place.Unresponsive, "Unresponsive"),
		faulty("builder", place.FailedStart, "Failed"),
	}

	sent := notified(t, fine, broken, broken, nil, broken)

	assert.Equal(t, []app.Notification{
		{Bot: "tester", Title: "tester stopped responding", Body: "No word from it since 14:02"},
		{Bot: "builder", Title: "builder couldn't start", Body: "Open garam to see why."},
	}, sent)
}

func TestNotifier_TellsAgainAfterABotRecovered(t *testing.T) {
	fine := []place.Bot{{Name: "tester"}}
	broken := []place.Bot{faulty("tester", place.Unresponsive, "Unresponsive")}

	assert.Len(t, notified(t, fine, broken, fine, broken), 2)
}

func TestNotifier_TellsNothingOfWhatItsFirstReadHolds(t *testing.T) {
	broken := []place.Bot{faulty("tester", place.Unresponsive, "Unresponsive")}

	assert.Empty(t, notified(t, nil, broken, broken))
}

func TestNotifier_TellsOfABotThatArrivesFailed(t *testing.T) {
	sent := notified(t, []place.Bot{}, []place.Bot{faulty("new", place.FailedStart, place.ReasonBotInvalid)})

	assert.Equal(t, []app.Notification{{Bot: "new", Title: "new couldn't start", Body: "Open garam to see why."}}, sent)
}
