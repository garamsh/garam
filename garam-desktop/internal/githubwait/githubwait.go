// Package githubwait ends a bot's wait for a pull request or a CI run
// when its state changes (ADR-0450 decisions 21 and 22). The hub asks
// GitHub's REST API itself, with the sign-in the GitHub connector keeps,
// only for a bot given that connector, checked at each request, and
// keeps of an answer only a state: no comment, title or body.
package githubwait

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/lib/errorx"
)

// API is GitHub's REST API.
const API = "https://api.github.com"

const (
	// DefaultDeadline is how long a wait runs unless it says.
	DefaultDeadline = 7 * 24 * time.Hour
	// between is how often GitHub is asked about one wait, at most.
	between = time.Minute
	// sweepEvery is how often the waits are looked over.
	sweepEvery = 10 * time.Second
	// answerWait and answerLimit bound one answer of GitHub's.
	answerWait  = 30 * time.Second
	answerLimit = 4 << 20
	// checksRead is the most check runs of one commit that are watched,
	// which is one page of GitHub's.
	checksRead = 100
)

// The states a wait ends from. A pull request or a CI run already in a
// final one has nothing to wait for.
const (
	stateOpen     = "open"
	stateDraft    = "draft"
	stateClosed   = "closed"
	stateMerged   = "merged"
	stateRunning  = "running"
	stateFinished = "finished"
)

var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}$`)
	refName        = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)

	errUngiven = errorx.New(errorx.KindPermissionDenied, "you are not given the GitHub connector")
	// errUnreadable is an answer that asking again will not change.
	errUnreadable = errorx.New(errorx.KindNotFound,
		"GitHub does not show that to the owner's sign-in, or there is nothing there")
	// errLater is an answer that asking again may change.
	errLater = errorx.New(errorx.KindUnavailable, "GitHub did not answer; try again later")
)

// Target is what a wait is for: the pull request PullRequest of
// Repository, or the check runs of its commit Ref.
type Target struct {
	Repository  string
	PullRequest int
	Ref         string
}

func (t Target) about() string {
	if t.Ref != "" {
		return fmt.Sprintf("the CI run of %s at %s", t.Repository, t.Ref)
	}
	return fmt.Sprintf("pull request %s#%d", t.Repository, t.PullRequest)
}

func (t Target) check() error {
	_, name, _ := strings.Cut(t.Repository, "/")
	if !repositoryName.MatchString(t.Repository) || name == "." || name == ".." {
		return errorx.New(errorx.KindInvalidArgument, "repository is owner/name")
	}
	if (t.PullRequest > 0) == (t.Ref != "") || t.PullRequest < 0 {
		return errorx.New(errorx.KindInvalidArgument, "give pull_request or checks_of, one of them")
	}
	if t.Ref != "" && (!refName.MatchString(t.Ref) ||
		slices.ContainsFunc(strings.Split(t.Ref, "/"), func(p string) bool { return p == "" || p == "." || p == ".." })) {
		return errorx.New(errorx.KindInvalidArgument, "checks_of is a commit, a branch or a tag")
	}
	return nil
}

// watched is what is kept of a wait to read it again.
type watched struct {
	Repository  string `json:"repository"`
	PullRequest int    `json:"pullRequest,omitempty"`
	Ref         string `json:"ref,omitempty"`
	// ETag makes the next request conditional, State is what the last
	// answer held, and Read when GitHub was last asked, in milliseconds.
	ETag  string `json:"etag,omitempty"`
	State string `json:"state,omitempty"`
	Read  int64  `json:"read"`
}

func (w watched) String() string {
	data, _ := json.Marshal(w)
	return string(data)
}

// Messages keeps the waits.
type Messages interface {
	AddWait(ctx context.Context, bot, task string, when message.When) (message.Wait, error)
	CancelWait(ctx context.Context, bot, task, id string) error
	Watches(ctx context.Context) ([]message.Watch, error)
	Watching(ctx context.Context, id, data string) error
	EndWatch(ctx context.Context, id, how string) error
	StopSwitch(ctx context.Context) (message.StopSwitch, error)
}

// Connectors holds the owner's GitHub sign-in.
type Connectors interface {
	List(ctx context.Context) ([]connectors.Connector, error)
	WithToken(ctx context.Context, id string, call func(connectors.Token) error) error
}

// Allowed says whether bot may call the connector id now.
type Allowed func(ctx context.Context, bot, id string) (bool, error)

// Service makes and watches the waits for GitHub.
type Service struct {
	messages   Messages
	connectors Connectors
	allowed    Allowed
	api        string
	client     *http.Client
	now        func() time.Time
}

// New returns a Service that asks api, which is API outside tests.
func New(messages Messages, held Connectors, allowed Allowed, api string, now func() time.Time) *Service {
	return &Service{
		messages: messages, connectors: held, allowed: allowed, api: api, now: now,
		// A redirect is not followed, so the token goes to api alone.
		client: &http.Client{
			Timeout:       answerWait,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Wait makes a wait of bot, in the turn task, that ends when what
// target names changes, and at the time of when at the latest, which is
// DefaultDeadline ahead where when says none. The wait is made before
// GitHub is asked, so that a turn that may make none asks nothing.
func (s *Service) Wait(
	ctx context.Context, bot, task string, target Target, when message.When,
) (message.Wait, error) {
	if err := target.check(); err != nil {
		return message.Wait{}, err
	}
	connector, err := s.given(ctx, bot)
	if err != nil {
		return message.Wait{}, err
	}
	if when.At.IsZero() && when.After == 0 {
		when.After = DefaultDeadline
	}
	w := watched{
		Repository: target.Repository, PullRequest: target.PullRequest, Ref: target.Ref,
		Read: s.now().UnixMilli(),
	}
	when.Watch = &message.Watched{About: target.about(), Data: w.String()}
	made, err := s.messages.AddWait(ctx, bot, task, when)
	if err != nil {
		return message.Wait{}, err
	}
	w.State, w.ETag, err = s.read(ctx, connector, w)
	if err == nil && (w.State == stateClosed || w.State == stateMerged || w.State == stateFinished) {
		err = errorx.New(errorx.KindFailedPrecondition,
			fmt.Sprintf("%s is %s already: read it now", target.about(), w.State))
	}
	if err != nil {
		return message.Wait{}, errors.Join(err, s.messages.CancelWait(ctx, bot, task, made.ID))
	}
	return made, s.messages.Watching(ctx, made.ID, w.String())
}

// Run sweeps every sweepEvery until ctx ends.
func (s *Service) Run(
	ctx context.Context, sleep func(context.Context, time.Duration) error, failed func(error),
) {
	for sleep(ctx, sweepEvery) == nil {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			failed(err)
		}
	}
}

// Sweep looks over the waits: one whose bot is no longer given the
// connector ends, and one not asked about for a minute is asked about.
// Nothing is asked while the stop switch is on.
func (s *Service) Sweep(ctx context.Context) error {
	stop, err := s.messages.StopSwitch(ctx)
	if err != nil || stop.On {
		return err
	}
	all, err := s.messages.Watches(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range all {
		if err := s.look(ctx, one); err != nil {
			failed = append(failed, fmt.Errorf("watch the wait %s: %w", one.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (s *Service) look(ctx context.Context, one message.Watch) error {
	var w watched
	if err := json.Unmarshal([]byte(one.Data), &w); err != nil {
		return errorx.Wrap(err, "read what is kept of it")
	}
	connector, err := s.given(ctx, one.Bot)
	if errors.Is(err, errUngiven) {
		return s.messages.EndWatch(ctx, one.ID, message.EndUngiven)
	}
	if err != nil {
		return err
	}
	now := s.now()
	if now.Sub(time.UnixMilli(w.Read)) < between {
		return nil
	}
	w.Read = now.UnixMilli()
	state, etag, err := s.read(ctx, connector, w)
	switch {
	case errors.Is(err, errUnreadable), errors.Is(err, connectors.ErrSignInAgain):
		return s.messages.EndWatch(ctx, one.ID, message.EndUnreadable)
	case err != nil:
		return errors.Join(err, s.messages.Watching(ctx, one.ID, w.String()))
	// No state is kept where the first read never finished.
	case w.State != "" && state != w.State:
		return s.messages.EndWatch(ctx, one.ID, message.EndChanged)
	}
	w.State, w.ETag = state, etag
	return s.messages.Watching(ctx, one.ID, w.String())
}

// given answers the GitHub connector bot may call now.
func (s *Service) given(ctx context.Context, bot string) (string, error) {
	all, err := s.connectors.List(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range all {
		if c.Provider != connectors.GitHub.Key {
			continue
		}
		may, err := s.allowed(ctx, bot, c.ID)
		if err != nil {
			return "", err
		}
		if may {
			return c.ID, nil
		}
	}
	return "", errUngiven
}

// read asks GitHub for the state of w, conditionally where w holds an
// ETag: an unchanged answer is the state w holds.
func (s *Service) read(ctx context.Context, connector string, w watched) (state, etag string, err error) {
	at, err := url.Parse(s.api)
	if err != nil {
		return "", "", errorx.Wrap(err, "read GitHub's address")
	}
	if w.Ref != "" {
		at = at.JoinPath("repos", w.Repository, "commits", w.Ref, "check-runs")
		at.RawQuery = fmt.Sprintf("per_page=%d", checksRead)
	} else {
		at = at.JoinPath("repos", w.Repository, "pulls", fmt.Sprint(w.PullRequest))
	}
	err = s.connectors.WithToken(ctx, connector, func(token connectors.Token) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
		if err != nil {
			return errorx.Wrap(err, "ask GitHub")
		}
		request.Header.Set("Accept", "application/vnd.github+json")
		request.Header.Set("Authorization", "Bearer "+string(token))
		if w.ETag != "" {
			request.Header.Set("If-None-Match", w.ETag)
		}
		answer, err := s.client.Do(request)
		if err != nil {
			return errLater
		}
		defer func() { _ = answer.Body.Close() }()
		switch {
		case answer.StatusCode == http.StatusNotModified && w.ETag != "":
			state, etag = w.State, w.ETag
			return nil
		case answer.StatusCode == http.StatusOK:
			etag = answer.Header.Get("ETag")
			state, err = stateOf(w, io.LimitReader(answer.Body, answerLimit))
			return err
		case answer.StatusCode == http.StatusUnauthorized:
			return connectors.ErrSignInAgain
		// A rate limit answers 403 or 429, as a refusal does 403.
		case answer.StatusCode >= http.StatusInternalServerError,
			answer.StatusCode == http.StatusTooManyRequests,
			answer.Header.Get("Retry-After") != "",
			answer.Header.Get("X-RateLimit-Remaining") == "0":
			return errLater
		}
		return errUnreadable
	})
	return state, etag, err
}

// stateOf takes the state of w out of body and leaves the rest.
func stateOf(w watched, body io.Reader) (string, error) {
	var a struct {
		State  string `json:"state"`
		Merged bool   `json:"merged"`
		Draft  bool   `json:"draft"`
		Total  int    `json:"total_count"`
		Runs   []struct {
			Status string `json:"status"`
		} `json:"check_runs"`
	}
	if err := json.NewDecoder(body).Decode(&a); err != nil {
		return "", errLater
	}
	if w.Ref != "" {
		if a.Total > checksRead {
			return "", errUnreadable
		}
		if a.Total == 0 {
			return stateRunning, nil
		}
		for _, run := range a.Runs {
			if run.Status != "completed" {
				return stateRunning, nil
			}
		}
		return stateFinished, nil
	}
	switch {
	case a.Merged:
		return stateMerged, nil
	case a.State == stateClosed:
		return stateClosed, nil
	case a.State != stateOpen:
		return "", errLater
	case a.Draft:
		return stateDraft, nil
	}
	return stateOpen, nil
}
