package bottool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/githubwait"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// GitHubWaits makes a wait for a pull request or a CI run
// (ADR-0450 decision 22).
type GitHubWaits interface {
	Wait(ctx context.Context, bot, task string, target githubwait.Target, when message.When) (message.Wait, error)
}

// WithGitHubWaits lets make_wait wait for GitHub.
func WithGitHubWaits(w GitHubWaits) Option {
	return func(s *service) { s.github = w }
}

var waitTools = [...]Tool{
	{
		Name: MakeWait,
		Description: "Have garam wake you once, in your chat with your owner. For a time, give after_minutes " +
			"or at, at least 1 minute and at most 30 days ahead. For a GitHub pull request or CI run, give " +
			"repository and pull_request or checks_of: you are woken when the pull request is closed, merged " +
			"or leaves or becomes a draft, or when every check of the commit has finished, and at after_minutes or at " +
			"at the latest, 7 days where you give neither. This needs the GitHub connector. The wake says only " +
			"that the state changed, so say in your answer what you will do then, and read it when woken. " +
			"You hold at most 30 waits. In note, say in one short line what you will do then, for your owner to read.",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"after_minutes":{"type":"integer","minimum":1,"maximum":43200,"description":"Minutes from now"},` +
			`"at":{"type":"string","description":"The time in RFC 3339, with its zone, such as 2027-01-02T09:00:00+09:00"},` +
			`"repository":{"type":"string","description":"A GitHub repository as owner/name"},` +
			`"pull_request":{"type":"integer","minimum":1,"description":"The number of a pull request of repository"},` +
			`"checks_of":{"type":"string","description":"A commit, branch or tag of repository whose checks to wait for"},` +
			`"note":{"type":"string","maxLength":200,"description":"What you will do when woken, shown to your owner"}},` +
			`"additionalProperties":false}`),
	},
	{
		Name:        ListWaits,
		Description: "List the waits you hold, by id, time and what they are for.",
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
		Repository   string `json:"repository"`
		PullRequest  int    `json:"pull_request"`
		ChecksOf     string `json:"checks_of"`
		Note         string `json:"note"`
	}
	if err := arguments(c, &a); err != nil {
		return nil, err
	}
	github := a.Repository != "" || a.PullRequest != 0 || a.ChecksOf != ""
	none := a.AfterMinutes == nil && a.At == ""
	if (a.AfterMinutes != nil && a.At != "") || (none && !github) {
		return nil, errorx.New(errorx.KindInvalidArgument, "give after_minutes or at, one of them")
	}
	when := message.When{Note: a.Note}
	if a.AfterMinutes != nil {
		// A number past the limit stays past it and cannot overflow, and
		// zero is read as too near.
		when.After = time.Duration(min(max(*a.AfterMinutes, -1), 1_000_000)) * time.Minute
		if when.After == 0 {
			when.After = -time.Minute
		}
	} else if a.At != "" {
		at, err := time.Parse(time.RFC3339, a.At)
		if err != nil {
			return nil, errorx.New(errorx.KindInvalidArgument, "at is not a time in RFC 3339 with its zone")
		}
		when.At = at
	}
	if !github {
		return s.messages.AddWait(ctx, c.Bot, c.Task, when)
	}
	if s.github == nil {
		return nil, errorx.New(errorx.KindFailedPrecondition, "this PC cannot wait for GitHub")
	}
	target := githubwait.Target{Repository: a.Repository, PullRequest: a.PullRequest, Ref: a.ChecksOf}
	return s.github.Wait(ctx, c.Bot, c.Task, target, when)
}

func (s *service) listWaits(ctx context.Context, c Call) (any, error) {
	if err := arguments(c, &struct{}{}); err != nil {
		return nil, err
	}
	held, err := s.messages.Waits(ctx, c.Bot, c.Task)
	if held == nil {
		held = []message.Wait{}
	}
	// A note was written in another turn, maybe one that read outside
	// content, and this answer carries no mark of that (ADR-0457 decision
	// 22): it is for the owner alone.
	for i := range held {
		held[i].Note = ""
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
