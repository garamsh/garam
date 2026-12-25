package botsession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// MaxPage bounds what is read of one answer of the session's events. A longer one is read in parts (Page).
const MaxPage = 32 << 20

// Page reads the events of an answer to an events read, and the number to read after next. Of an answer cut
// off, as at MaxPage, it answers the whole events before the cut: they are numbered without a gap (EVT-1), so
// the last one's number is where the next read goes on. What a tool was called with is left out.
func Page(answer []byte) ([]agent.Event, uint64, error) {
	d := json.NewDecoder(bytes.NewReader(answer))
	events := []agent.Event{}
	next, err := page(d, func(e agent.Event) {
		if e.Call != nil {
			e.Call.Input = nil
		}
		events = append(events, e)
	})
	if err != nil && len(events) > 0 {
		return events, events[len(events)-1].Seq, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("decode the session's events: %w", err)
	}

	return events, next, nil
}

func page(d *json.Decoder, take func(agent.Event)) (next uint64, err error) {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return 0, errors.Join(errors.New("no object"), err)
	}
	for d.More() {
		member, err := d.Token()
		if err != nil {
			return 0, err
		}
		switch member {
		case "events":
			t, err := d.Token()
			if err == nil && t == nil {
				continue // null, which Go writes for none
			}
			if err != nil || t != json.Delim('[') {
				return 0, errors.Join(errors.New("no list of events"), err)
			}
			for d.More() {
				var e agent.Event
				if err := d.Decode(&e); err != nil {
					return 0, err
				}
				take(e)
			}
			if _, err := d.Token(); err != nil {
				return 0, err
			}
		case "next":
			if err := d.Decode(&next); err != nil {
				return 0, err
			}
		default:
			var other json.RawMessage
			if err := d.Decode(&other); err != nil {
				return 0, err
			}
		}
	}
	_, err = d.Token()

	return next, err
}

// MaxSaid is the most bytes of a task's words that are kept of it.
const MaxSaid = 1 << 20

// endPoll is how often LastEnd looks for the end of a task it stopped.
const endPoll = 100 * time.Millisecond

// LastEnd is End for a caller that ends the workspace next. It stops a task that still runs, so that none ends
// between the read and the workspace's end with nobody to know. A task that the stop cut short has no end, and
// one that was complete before the stop came has.
func LastEnd(ctx context.Context, dial Dial, token string) ([]agent.Event, error) {
	events, err := End(ctx, dial, token)
	if err != nil || len(events) > 0 {
		return events, err
	}
	client := clientOf(dial)
	work, task := of(ctx, client, token)
	if work == None || work == Working && task == "" {
		return nil, nil
	}
	if work == Working {
		res, err := call(ctx, client, http.MethodPost, token, "sessions/"+ID+"/tasks/"+url.PathEscape(task)+"/stop")
		if err != nil {
			return nil, err
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusAccepted {
			return nil, fmt.Errorf("the adapter answered a stop %s", res.Status)
		}
	}
	for {
		// Of one that runs nothing any more, the end is there.
		events, err := End(ctx, dial, token)
		if err != nil || work == Idle && len(events) == 0 {
			return nil, err
		}
		if len(events) > 0 {
			if work == Working && events[len(events)-1].Outcome != agent.OutcomeCompleted {
				return nil, nil
			}
			return events, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(endPoll):
		}
	}
}

// End is what a caller needs of the session's last task where that has ended: what it said, up to MaxSaid,
// that it called a tool, and its end. It is none where the adapter holds no session, or where its last task
// still runs or there was none.
func End(ctx context.Context, dial Dial, token string) ([]agent.Event, error) {
	client := clientOf(dial)
	var last end
	for after := uint64(0); ; {
		res, err := call(ctx, client, http.MethodGet, token, "sessions/"+ID+"/events?wait=0&after="+strconv.FormatUint(after, 10))
		if err != nil {
			return nil, err
		}
		answer, err := io.ReadAll(io.LimitReader(res.Body, MaxPage))
		res.Body.Close()
		switch {
		case res.StatusCode == http.StatusNotFound:
			return nil, nil
		case res.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("the adapter answered %s", res.Status)
		case err != nil:
			return nil, err
		}
		events, next, err := Page(answer)
		if err != nil {
			return nil, err
		}
		for _, e := range events {
			last.take(e)
		}
		if next <= after {
			break
		}
		after = next
	}
	if !last.done {
		return nil, nil
	}

	return last.events, nil
}

// end is what is kept of one task.
type end struct {
	events      []agent.Event
	task        string
	said        int
	acted, done bool
}

func (t *end) take(e agent.Event) {
	if e.Task != t.task {
		*t = end{task: e.Task}
	}
	kept := agent.Event{Seq: e.Seq, Task: e.Task, Type: e.Type, Parent: e.Parent}
	switch e.Type {
	case agent.EventMessage:
		if e.Parent != "" || t.said >= MaxSaid {
			return
		}
		kept.Text = cut(e.Text, MaxSaid-t.said)
		t.said += len(kept.Text)
	case agent.EventToolCall, agent.EventToolResult:
		if t.acted {
			return
		}
		t.acted = true
	case agent.EventTaskDone:
		t.done, kept.Outcome, kept.Reason = true, e.Outcome, e.Reason
	case agent.EventConversationStarted:
	default:
		return
	}
	t.events = append(t.events, kept)
}

// cut is text cut to most bytes at a rune's start.
func cut(text string, most int) string {
	if len(text) <= most {
		return text
	}
	for most > 0 && !utf8.RuneStart(text[most]) {
		most--
	}

	return text[:most]
}
