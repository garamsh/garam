package mvmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// maxEventPage bounds a page of the event log the hub reads.
const maxEventPage = 8 << 20

// The event types of mvmd's LLM gateway (garamsh/mvmd#1029), each
// under the name the Machine API's event log is expected to carry and
// the name the gateway's decision gives it; the hub takes either.
var (
	llmUsageTypes = []string{"llm-usage", "machine.llm-usage"}
	llmLimitTypes = []string{"llm-limit", "machine.llm-limit"}
)

// ErrCursorExpired is a cursor older than the event log keeps: the
// reader starts again from the log's start.
var ErrCursorExpired = errorx.NewWithCode(errorx.KindFailedPrecondition, "mvmd.cursor_expired",
	"mvmd's event log no longer keeps the events after this cursor", nil)

// Events reads the LLM gateway's events from the event log of the
// caller's Machines on this PC's Machine API (ADR-0304).
type Events struct {
	repository Repository
}

// NewEvents returns the Events of the PC whose Host repository keeps.
func NewEvents(repository Repository) *Events {
	return &Events{repository: repository}
}

// EventPage is a page of the LLM gateway's events, oldest first, and
// the cursor the next page is read after.
type EventPage struct {
	Events []secret.UsageEvent
	// Cursor is where the next read starts; Read answers the cursor it
	// was given where the log holds nothing after it.
	Cursor string
	// More reports that the log answered events, so another page may
	// follow at once.
	More bool
}

// event is one event of the log, as much of it as the hub reads. The
// Machine API's own types carry no field of the LLM gateway, which its
// client library skips, so the hub reads the log's JSON itself.
type event struct {
	Type         string    `json:"type"`
	Machine      string    `json:"machine"`
	ID           string    `json:"id"`
	Time         time.Time `json:"time"`
	Binding      string    `json:"binding"`
	Model        string    `json:"model"`
	Requests     int64     `json:"requests"`
	InputTokens  int64     `json:"inputTokens"`
	OutputTokens int64     `json:"outputTokens"`
	Refused      int64     `json:"refused"`
	Limit        string    `json:"limit"`
}

// Read answers the LLM gateway's events after since, the whole log the
// Machine API keeps where since is empty. A PC that does not run mvmd
// for garam answers no event and since. A cursor older than the log
// keeps is ErrCursorExpired; every other event type is skipped.
func (e *Events) Read(ctx context.Context, since string) (EventPage, error) {
	host, err := e.repository.Get(ctx)
	if err != nil || !host.Ready() {
		return EventPage{Cursor: since}, err
	}
	hc, _, err := httpClient(host)
	if err != nil {
		return EventPage{Cursor: since}, err
	}
	base, err := url.Parse(host.MachineAPI)
	if err != nil {
		return EventPage{Cursor: since}, errorx.Wrap(ErrCredential, err.Error())
	}
	u := base.JoinPath(machineapi.PathPrefix, "events")
	if since != "" {
		u.RawQuery = url.Values{"since": {since}}.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return EventPage{Cursor: since}, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return EventPage{Cursor: since}, called(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEventPage+1))
	if err != nil {
		return EventPage{Cursor: since}, called(err)
	}
	if len(data) > maxEventPage {
		return EventPage{Cursor: since}, errorx.Wrap(ErrUnreachable, fmt.Sprintf("a page of the event log is above %d bytes", maxEventPage))
	}
	if resp.StatusCode >= http.StatusBadRequest {
		var body machineapi.ErrorBody
		if json.Unmarshal(data, &body) != nil || body.Error == "" {
			body.Error = strings.TrimSpace(string(data))
		}
		if resp.StatusCode == http.StatusGone || body.Code == machineapi.CodeCursorExpired {
			return EventPage{Cursor: since}, errorx.Wrap(ErrCursorExpired, body.Error)
		}
		return EventPage{Cursor: since}, called(&machineapi.Error{Status: resp.StatusCode, Message: body.Error, Code: body.Code})
	}
	var page struct {
		Events []json.RawMessage `json:"events"`
		Cursor string            `json:"cursor"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		return EventPage{Cursor: since}, errorx.Wrap(ErrUnreachable, err.Error())
	}
	answer := EventPage{Cursor: page.Cursor, More: len(page.Events) > 0, Events: []secret.UsageEvent{}}
	if answer.Cursor == "" {
		answer.Cursor = since
	}
	for _, raw := range page.Events {
		var ev event
		if json.Unmarshal(raw, &ev) != nil {
			continue
		}
		usage, limit := slices.Contains(llmUsageTypes, ev.Type), slices.Contains(llmLimitTypes, ev.Type)
		if !usage && !limit {
			continue
		}
		u := secret.UsageEvent{ID: ev.ID, Machine: ev.Machine, At: ev.Time, Binding: ev.Binding, Model: ev.Model}
		if usage {
			u.Requests, u.InputTokens, u.OutputTokens, u.Refused = ev.Requests, ev.InputTokens, ev.OutputTokens, ev.Refused
		} else {
			u.Reached, u.Limit = true, ev.Limit
		}
		answer.Events = append(answer.Events, u)
	}
	return answer, nil
}
