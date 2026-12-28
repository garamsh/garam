package githubwait

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

// The reads GitHub cannot answer, by which a caller tells what to say.
var (
	// ErrUngiven is a bot not given the GitHub connector.
	ErrUngiven = errUngiven
	// ErrUnreadable is what GitHub does not show to the owner's sign-in.
	ErrUnreadable = errUnreadable
	// ErrLater is an answer that asking again may change.
	ErrLater = errLater
	// ErrStopped is a read not made while the stop switch is on.
	ErrStopped = errStopped
)

const (
	// listed is the most repositories or pull requests offered, which is
	// one page of GitHub's.
	listed = 100
	// titleRunes is the most of a pull request's title that is shown.
	titleRunes = 120
)

// Reading is what GitHub last answered about a target: its state, the
// ETag that makes the next request conditional, and when a final state
// was reached, zero where GitHub does not say.
type Reading struct {
	State string    `json:"state,omitempty"`
	ETag  string    `json:"etag,omitempty"`
	Ended time.Time `json:"ended,omitzero"`
}

// Done says whether nothing is waited for past what was read: a pull
// request closed or merged, or a CI run whose every suite finished.
func (r Reading) Done() bool { return final(r.State) }

// Look reads target for bot, which must be given the GitHub connector
// now, over the same path and sign-in as a wait. last is the answer of
// the read before, zero for none, and one thing is asked about once a
// minute whoever asks. Nothing is asked while the stop switch is on.
func (s *Service) Look(ctx context.Context, bot string, target Target, last Reading) (Reading, error) {
	if err := target.Check(); err != nil {
		return Reading{}, err
	}
	connector, err := s.given(ctx, bot)
	if err != nil {
		return Reading{}, err
	}
	s.prune()
	_, got, err := s.ask(ctx, connector, watched{
		Repository: target.Repository, PullRequest: target.PullRequest, Ref: target.Ref, Checks: target.Checks,
		State: last.State, ETag: last.ETag, Ended: last.Ended,
	})
	if errors.Is(err, connectors.ErrSignInAgain) {
		err = errors.Join(ErrUnreadable, err)
	}
	if err != nil {
		return Reading{}, err
	}
	return got, nil
}

// PullRequest is an open pull request as the owner picks one. Its title
// is another's text: it is shown to the owner as text and no more. It is
// not kept, not logged and not given to a bot (ADR-0474).
type PullRequest struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// Repositories answers the repositories the sign-in that bot is given
// reaches, the latest pushed first, as owner/name. The owner asks, so
// the stop switch does not hold it (ADR-0450 decision 23).
func (s *Service) Repositories(ctx context.Context, bot string) ([]string, error) {
	var answer []struct {
		FullName string `json:"full_name"`
	}
	if err := s.list(ctx, bot, []string{"user", "repos"}, "sort=pushed&per_page=100", &answer); err != nil {
		return nil, err
	}
	all := make([]string, 0, len(answer))
	for _, r := range answer {
		if repositoryName.MatchString(r.FullName) {
			all = append(all, r.FullName)
		}
	}
	return all, nil
}

// PullRequests answers the open pull requests of repository, the latest
// first.
func (s *Service) PullRequests(ctx context.Context, bot, repository string) ([]PullRequest, error) {
	if err := (Target{Repository: repository, PullRequest: 1}).Check(); err != nil {
		return nil, err
	}
	var answer []PullRequest
	path := []string{"repos", repository, "pulls"}
	if err := s.list(ctx, bot, path, "state=open&per_page=100", &answer); err != nil {
		return nil, err
	}
	for i := range answer {
		answer[i].Title = shownTitle(answer[i].Title)
	}
	return answer[:min(len(answer), listed)], nil
}

func (s *Service) list(ctx context.Context, bot string, path []string, query string, into any) error {
	connector, err := s.given(ctx, bot)
	if err != nil {
		return err
	}
	s.guard.Lock()
	until := s.blocked[connector]
	s.guard.Unlock()
	if s.now().Before(until) {
		return ErrLater
	}
	_, _, err = s.get(ctx, connector, path, query, "", decoded(into))
	if errors.Is(err, connectors.ErrSignInAgain) {
		err = errors.Join(ErrUnreadable, err)
	}
	return err
}

// shownTitle is title on one line, of bounded length, with no control
// or formatting character.
func shownTitle(title string) string {
	title = strings.Join(strings.FieldsFunc(title, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf)
	}), " ")
	if runes := []rune(title); len(runes) > titleRunes {
		return string(runes[:titleRunes]) + "…"
	}
	return title
}
