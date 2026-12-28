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
	"strconv"
	"strings"
	"sync"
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
	// suitesRead is the most check suites of one commit that are watched,
	// which is one page of GitHub's.
	suitesRead = 100
	// atOnce is how many waits one sweep asks about together, so that one
	// slow answer holds up no other.
	atOnce = 4
	// actions is GitHub's own CI, whose suite holds no run between jobs.
	actions = "github-actions"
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
	// errStopped is a request not made while the stop switch is on.
	errStopped = errorx.New(errorx.KindFailedPrecondition, "everything is stopped")
)

// Target is what is waited for: the pull request PullRequest of
// Repository, or the CI of its commit Ref, or with Checks the CI of the
// commit that pull request stands at when it is read.
type Target struct {
	Repository  string
	PullRequest int
	Ref         string
	Checks      bool
}

func (t Target) about() string {
	if t.Ref != "" {
		return fmt.Sprintf("the CI run of %s at %s", t.Repository, t.Ref)
	}
	if t.Checks {
		return fmt.Sprintf("the CI run of %s#%d", t.Repository, t.PullRequest)
	}
	return fmt.Sprintf("pull request %s#%d", t.Repository, t.PullRequest)
}

// Check says whether t names something of GitHub's.
func (t Target) Check() error {
	_, name, _ := strings.Cut(t.Repository, "/")
	if !repositoryName.MatchString(t.Repository) || name == "." || name == ".." {
		return errorx.New(errorx.KindInvalidArgument, "repository is owner/name")
	}
	if (t.PullRequest > 0) == (t.Ref != "") || t.PullRequest < 0 || t.Checks && t.PullRequest == 0 {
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
	Checks      bool   `json:"checks,omitempty"`
	// ETag makes the next request conditional, State is what the last
	// answer held, and Read when GitHub was last asked, in milliseconds.
	ETag  string `json:"etag,omitempty"`
	State string `json:"state,omitempty"`
	Read  int64  `json:"read"`
	// Ended is when a final State was reached.
	Ended time.Time `json:"ended,omitzero"`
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
	Watching(ctx context.Context, id, data string, seen time.Time) error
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

// PermitsInTask says whether the task may use the connector id: true for
// a task no automation gave, and else whether that automation allows one
// of its tools.
type PermitsInTask func(ctx context.Context, task, id string) (bool, error)

// reading is the last answer about one thing, which every wait for it
// shares, so that it is asked about once a minute whoever waits.
type reading struct {
	mu   sync.Mutex
	at   time.Time
	last Reading
	err  error
}

// Service makes and watches the waits for GitHub.
type Service struct {
	messages   Messages
	connectors Connectors
	allowed    Allowed
	inTask     PermitsInTask
	api        string
	client     *http.Client
	now        func() time.Time

	// guard holds readings and blocked: until when GitHub asked not to be
	// asked again with a connector's sign-in.
	guard    sync.Mutex
	readings map[string]*reading
	blocked  map[string]time.Time
}

// New returns a Service that asks api, which is API outside tests.
func New(
	messages Messages, held Connectors, allowed Allowed, inTask PermitsInTask, api string, now func() time.Time,
) *Service {
	return &Service{
		messages: messages, connectors: held, allowed: allowed, inTask: inTask, api: api, now: now,
		readings: map[string]*reading{}, blocked: map[string]time.Time{},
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
	if err := target.Check(); err != nil {
		return message.Wait{}, err
	}
	connector, err := s.given(ctx, bot)
	if err != nil {
		return message.Wait{}, err
	}
	if may, err := s.inTask(ctx, task, connector); err != nil || !may {
		if err == nil {
			err = errorx.New(errorx.KindPermissionDenied,
				"the automation that gave this task allows no tool of the GitHub connector")
		}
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
	at, got, err := s.ask(ctx, connector, w)
	if err == nil && got.Done() {
		err = errorx.New(errorx.KindFailedPrecondition,
			fmt.Sprintf("%s is %s already: read it now", target.about(), got.State))
	}
	// What follows holds although the call is cut off: a wait left with
	// nothing read would watch from whatever it found later.
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		return message.Wait{}, errors.Join(err, s.messages.CancelWait(ctx, bot, task, made.ID))
	}
	w.State, w.ETag = got.State, got.ETag
	return made, s.messages.Watching(ctx, made.ID, w.String(), at)
}

// final says whether state is one nothing is waited for past.
func final(state string) bool {
	return state == stateClosed || state == stateMerged || state == stateFinished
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
// connector ends, and one not asked about for a minute is asked about,
// atOnce of them together. Nothing is asked while the stop switch is on.
func (s *Service) Sweep(ctx context.Context) error {
	stop, err := s.messages.StopSwitch(ctx)
	if err != nil || stop.On {
		return err
	}
	all, err := s.messages.Watches(ctx)
	if err != nil {
		return err
	}
	s.prune()
	var (
		running sync.WaitGroup
		guard   sync.Mutex
		failed  []error
		turns   = make(chan struct{}, atOnce)
	)
	for _, one := range all {
		turns <- struct{}{}
		running.Go(func() {
			defer func() { <-turns }()
			if err := s.look(ctx, one); err != nil {
				guard.Lock()
				defer guard.Unlock()
				failed = append(failed, fmt.Errorf("watch the wait %s: %w", one.ID, err))
			}
		})
	}
	running.Wait()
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
	at, got, err := s.ask(ctx, connector, w)
	switch {
	case errors.Is(err, errStopped):
		return nil
	case errors.Is(err, errUnreadable), errors.Is(err, connectors.ErrSignInAgain):
		return s.messages.EndWatch(ctx, one.ID, message.EndUnreadable)
	case err != nil:
		return errors.Join(err, s.messages.Watching(ctx, one.ID, w.String(), time.Time{}))
	// Where the first read never finished, only a final state says that
	// something came of it.
	case (w.State != "" && got.State != w.State) || (w.State == "" && got.Done()):
		return s.messages.EndWatch(ctx, one.ID, message.EndChanged)
	}
	w.State, w.ETag = got.State, got.ETag
	return s.messages.Watching(ctx, one.ID, w.String(), at)
}

// prune drops the readings old enough to hold back no request.
func (s *Service) prune() {
	s.guard.Lock()
	defer s.guard.Unlock()
	for key, r := range s.readings {
		if r.mu.TryLock() {
			if s.now().Sub(r.at) >= between {
				delete(s.readings, key)
			}
			r.mu.Unlock()
		}
	}
}

// ask answers the state of w and when GitHub gave it: what was answered
// within the last minute, and else what it answers now.
func (s *Service) ask(
	ctx context.Context, connector string, w watched,
) (at time.Time, last Reading, err error) {
	key := fmt.Sprintf("%s %s %d %s %t", connector, w.Repository, w.PullRequest, w.Ref, w.Checks)
	s.guard.Lock()
	r := s.readings[key]
	if r == nil {
		r = &reading{}
		s.readings[key] = r
	}
	until := s.blocked[connector]
	s.guard.Unlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	now := s.now()
	if !r.at.IsZero() && now.Sub(r.at) < between {
		return r.at, r.last, r.err
	}
	if now.Before(until) {
		return time.Time{}, Reading{}, errLater
	}
	stop, err := s.messages.StopSwitch(ctx)
	if err != nil {
		return time.Time{}, Reading{}, err
	}
	if stop.On {
		return time.Time{}, Reading{}, errStopped
	}
	if r.last.ETag != "" {
		w.State, w.ETag, w.Ended = r.last.State, r.last.ETag, r.last.Ended
	}
	r.at = now
	var got Reading
	got, r.err = s.read(ctx, connector, w)
	if r.err == nil {
		r.last = got
	}
	return r.at, r.last, r.err
}

// block keeps GitHub from being asked with connector's sign-in until the
// time its answer named.
func (s *Service) block(connector string, answer http.Header) {
	var until time.Time
	if after := answer.Get("Retry-After"); after != "" {
		if seconds, err := strconv.Atoi(after); err == nil {
			until = s.now().Add(time.Duration(seconds) * time.Second)
		} else if at, err := http.ParseTime(after); err == nil {
			until = at
		}
	}
	if answer.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(answer.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			if at := time.Unix(reset, 0); at.After(until) {
				until = at
			}
		}
	}
	s.guard.Lock()
	defer s.guard.Unlock()
	if until.After(s.blocked[connector]) {
		s.blocked[connector] = until
	}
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
// ETag: an unchanged answer is the state w holds. The CI of a pull
// request is read at the commit the pull request stands at now, which
// is asked first.
func (s *Service) read(ctx context.Context, connector string, w watched) (got Reading, err error) {
	if w.Checks {
		var pull struct {
			Head struct {
				SHA string `json:"sha"`
			} `json:"head"`
		}
		path := []string{"repos", w.Repository, "pulls", fmt.Sprint(w.PullRequest)}
		if _, _, err := s.get(ctx, connector, path, "", "", decoded(&pull)); err != nil {
			return Reading{}, err
		}
		if !refName.MatchString(pull.Head.SHA) {
			return Reading{}, errLater
		}
		w.Ref = pull.Head.SHA
	}
	path, query := []string{"repos", w.Repository, "pulls", fmt.Sprint(w.PullRequest)}, ""
	if w.Ref != "" {
		path = []string{"repos", w.Repository, "commits", w.Ref, "check-suites"}
		query = fmt.Sprintf("per_page=%d", suitesRead)
	}
	etag, unchanged, err := s.get(ctx, connector, path, query, w.ETag, func(body io.Reader) (err error) {
		got, err = stateOf(w, body)
		return err
	})
	if unchanged {
		return Reading{State: w.State, ETag: w.ETag, Ended: w.Ended}, nil
	}
	got.ETag = etag
	return got, err
}

// decoded reads an answer into v.
func decoded(v any) func(io.Reader) error {
	return func(body io.Reader) error {
		if err := json.NewDecoder(body).Decode(v); err != nil {
			return errLater
		}
		return nil
	}
}

// get asks GitHub for path with connector's sign-in and has take read
// the answer. With etag the request is conditional, and unchanged says
// that GitHub answered that nothing changed, which take does not see.
func (s *Service) get(
	ctx context.Context, connector string, path []string, query, etag string, take func(io.Reader) error,
) (answered string, unchanged bool, err error) {
	at, err := url.Parse(s.api)
	if err != nil {
		return "", false, errorx.Wrap(err, "read GitHub's address")
	}
	at = at.JoinPath(path...)
	at.RawQuery = query
	err = s.connectors.WithToken(ctx, connector, func(token connectors.Token) error {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, at.String(), nil)
		if err != nil {
			return errorx.Wrap(err, "ask GitHub")
		}
		request.Header.Set("Accept", "application/vnd.github+json")
		request.Header.Set("Authorization", "Bearer "+string(token))
		if etag != "" {
			request.Header.Set("If-None-Match", etag)
		}
		answer, err := s.client.Do(request)
		if err != nil {
			return errLater
		}
		defer func() { _ = answer.Body.Close() }()
		s.block(connector, answer.Header)
		switch {
		case answer.StatusCode == http.StatusNotModified && etag != "":
			unchanged = true
			return nil
		case answer.StatusCode == http.StatusOK:
			answered = answer.Header.Get("ETag")
			return take(io.LimitReader(answer.Body, answerLimit))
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
	return answered, unchanged, err
}

// stateOf takes the state of w, and when it was reached where it is
// final, out of body and leaves the rest.
func stateOf(w watched, body io.Reader) (Reading, error) {
	var a struct {
		State    string    `json:"state"`
		Merged   bool      `json:"merged"`
		Draft    bool      `json:"draft"`
		MergedAt time.Time `json:"merged_at"`
		ClosedAt time.Time `json:"closed_at"`
		Total    int       `json:"total_count"`
		Suites   []suite   `json:"check_suites"`
	}
	if err := json.NewDecoder(body).Decode(&a); err != nil {
		return Reading{}, errLater
	}
	if w.Ref != "" {
		if a.Total > suitesRead {
			return Reading{}, errUnreadable
		}
		return stateOfChecks(a.Suites), nil
	}
	switch {
	case a.Merged:
		return Reading{State: stateMerged, Ended: a.MergedAt}, nil
	case a.State == stateClosed:
		return Reading{State: stateClosed, Ended: a.ClosedAt}, nil
	case a.State != stateOpen:
		return Reading{}, errLater
	case a.Draft:
		return Reading{State: stateDraft}, nil
	}
	return Reading{State: stateOpen}, nil
}

// suite is one app's check suite of a commit.
type suite struct {
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
	Runs      int       `json:"latest_check_runs_count"`
	App       struct {
		Slug string `json:"slug"`
	} `json:"app"`
}

// stateOfChecks is finished once every suite that counts has completed,
// which a suite has not while a later job of it is still to be made, at
// the time the last of them did. A suite with no run counts for GitHub's
// own CI alone: another app is given one for every commit, and may leave
// it queued for good.
func stateOfChecks(suites []suite) Reading {
	got := Reading{State: stateRunning}
	for _, s := range suites {
		if s.Runs == 0 && s.App.Slug != actions {
			continue
		}
		if s.Status != "completed" {
			return Reading{State: stateRunning}
		}
		got.State = stateFinished
		if s.UpdatedAt.After(got.Ended) {
			got.Ended = s.UpdatedAt
		}
	}
	return got
}
