package bottool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

var waitTools = [...]Tool{
	{
		Name: MakeWait,
		Description: "Have garam wake you once at a time, at least 1 minute and at most 30 days ahead, " +
			"in your chat with your owner. Give after_minutes or at, not both. The wake says only that the " +
			"time has come, so say in your answer what you will do then. You hold at most 30 waits.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"after_minutes":{"type":"integer","minimum":1,"maximum":43200,"description":"Minutes from now"},` +
			`"at":{"type":"string","description":"The time in RFC 3339, with its zone, such as 2027-01-02T09:00:00+09:00"}},` +
			`"additionalProperties":false}`),
	},
	{
		Name:        ListWaits,
		Description: "List the waits you hold, by id and time.",
		Schema:      json.RawMessage(`{"type":"object","additionalProperties":false}`),
	},
	{
		Name:        CancelWait,
		Description: "Cancel one of your waits.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","description":"The wait's id, from list_waits"}},` +
			`"required":["id"],"additionalProperties":false}`),
	},
}

func (s *service) makeWait(ctx context.Context, c Call) (any, error) {
	var a struct {
		AfterMinutes *int   `json:"after_minutes"`
		At           string `json:"at"`
	}
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	if (a.AfterMinutes == nil) == (a.At == "") {
		return nil, errorx.New(errorx.KindInvalidArgument, "give after_minutes or at, one of them")
	}
	var when message.When
	if a.AfterMinutes != nil {
		// A number past the limit stays past it and cannot overflow, and
		// zero is read as too near.
		when.After = time.Duration(min(max(*a.AfterMinutes, -1), 1_000_000)) * time.Minute
		if when.After == 0 {
			when.After = -time.Minute
		}
	} else {
		at, err := time.Parse(time.RFC3339, a.At)
		if err != nil {
			return nil, errorx.New(errorx.KindInvalidArgument, "at is not a time in RFC 3339 with its zone")
		}
		when.At = at
	}
	return s.messages.AddWait(ctx, c.Bot, c.Task, when)
}

func (s *service) listWaits(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	held, err := s.messages.Waits(ctx, c.Bot, c.Task)
	if held == nil {
		held = []message.Wait{}
	}
	return map[string]any{"waits": held}, err
}

func (s *service) cancelWait(ctx context.Context, c Call) (any, error) {
	var a idArguments
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": a.ID}, s.messages.CancelWait(ctx, c.Bot, c.Task, a.ID)
}
