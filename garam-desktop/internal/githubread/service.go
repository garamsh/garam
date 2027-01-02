package githubread

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/lib/errorx"
)

// Service is what the owner's picks and a bot's reads are served by.
type Service interface {
	Picks(ctx context.Context) ([]Pick, error)
	// Pick picks a repository or changes what is chosen within it, keeps
	// the name and number GitHub answers for it, and says what it left.
	Pick(ctx context.Context, p Pick) (Picked, error)
	// Drop takes a repository out of the picks.
	Drop(ctx context.Context, repository string) error
	// PullRequest and Issue answer q for bot, which is given the GitHub
	// connector and asks of a picked repository.
	PullRequest(ctx context.Context, bot string, q Query) (Answer, error)
	Issue(ctx context.Context, bot string, q Query) (Answer, error)
	CI
	Repositories
	Writes
	Heavy
}

var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,39}/[A-Za-z0-9._-]{1,100}$`)
	appSlug        = regexp.MustCompile(`^[A-Za-z0-9-]{1,100}$`)

	errUngiven  = errorx.New(errorx.KindPermissionDenied, "you are not given the GitHub connector")
	errUnpicked = errorx.New(errorx.KindPermissionDenied, "your owner has not picked that repository for you")

	errAnotherApp = errorx.New(errorx.KindFailedPrecondition,
		"a trusted app's name now belongs to another app; take it out of the trusted apps, then add it again")
)

type service struct {
	repository Repository
	connectors Connectors
	allowed    func(ctx context.Context, bot, connector string) (bool, error)
	api        string
	client     *http.Client
	now        func() time.Time
	// transfers is WithTransfers's; nil fetches and pushes nothing.
	transfers Transfers
}

// Option sets what NewService is given besides its parts.
type Option func(*service)

// WithTransfers has the daemon's fetch and push served.
func WithTransfers(t Transfers) Option {
	return func(s *service) { s.transfers = t }
}

// NewService returns the Service over the GitHub REST and GraphQL API at
// api. allowed says whether bot may call the connector now.
func NewService(
	repository Repository, connectors Connectors,
	allowed func(ctx context.Context, bot, connector string) (bool, error), api string, now func() time.Time, options ...Option,
) Service {
	s := &service{
		repository: repository, connectors: connectors, allowed: allowed, api: api, now: now,
		client: &http.Client{
			Timeout: answerWait,
			// A redirect is an answer to read, not one to follow with the sign-in.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *service) Picks(ctx context.Context) ([]Pick, error) { return s.repository.Picks(ctx) }

func (s *service) Pick(ctx context.Context, p Pick) (Picked, error) {
	var picked Picked
	if err := checkRepository(p.Repository); err != nil {
		return picked, err
	}
	for _, app := range p.Apps {
		if !appSlug.MatchString(app.Slug) {
			return picked, errorx.New(errorx.KindInvalidArgument, "an app is named by its slug")
		}
	}
	connector, err := s.connector(ctx, func(string) (bool, error) { return true, nil })
	if err != nil {
		return picked, err
	}
	asking := session{s, connector}
	found, err := asking.find(ctx, p.Repository)
	if err != nil {
		return picked, err
	}
	p.Repository, p.ID = found.Name, found.ID
	if p.Workflows == nil {
		if p.Workflows, picked.WorkflowsUnread, err = asking.quiet(ctx, p.Repository); err != nil {
			return picked, err
		}
	}
	before, err := s.repository.Picks(ctx)
	if err != nil {
		return picked, err
	}
	apps := slices.Clone(p.Apps)
	for i, app := range apps {
		if apps[i], err = asking.app(ctx, app.Slug); err != nil {
			return picked, err
		}
		if anothers(before, p.ID, apps[i]) {
			return picked, errAnotherApp
		}
	}
	p.Apps = apps
	return picked, s.repository.Put(ctx, p)
}

func (s *service) Drop(ctx context.Context, repository string) error {
	return s.repository.Delete(ctx, repository)
}

// anothers says whether the repository id's pick trusts app's slug as
// the app of another number. The slug was given up and taken since, so
// the owner's trust does not pass to who took it.
func anothers(picks []Pick, id int64, app App) bool {
	return slices.ContainsFunc(picks, func(p Pick) bool {
		return p.ID == id && slices.ContainsFunc(p.Apps, func(trusted App) bool {
			return strings.EqualFold(trusted.Slug, app.Slug) && trusted.Bot != app.Bot
		})
	})
}

func checkRepository(repository string) error {
	_, name, _ := strings.Cut(repository, "/")
	if !repositoryName.MatchString(repository) || name == "." || name == ".." {
		return errorx.New(errorx.KindInvalidArgument, "repository is owner/name")
	}
	return nil
}

// picked answers the owner's pick of repository, which GitHub names in
// any case.
func (s *service) picked(ctx context.Context, repository string) (Pick, error) {
	if err := checkRepository(repository); err != nil {
		return Pick{}, err
	}
	picks, err := s.repository.Picks(ctx)
	if err != nil {
		return Pick{}, err
	}
	for _, p := range picks {
		if strings.EqualFold(p.Repository, repository) {
			return p, nil
		}
	}
	return Pick{}, errUnpicked
}

// given answers the GitHub connector bot may call now.
func (s *service) given(ctx context.Context, bot string) (string, error) {
	return s.connector(ctx, func(id string) (bool, error) { return s.allowed(ctx, bot, id) })
}

// connector answers the first GitHub connector may takes.
func (s *service) connector(ctx context.Context, may func(id string) (bool, error)) (string, error) {
	all, err := s.connectors.List(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range all {
		if c.Provider != connectors.GitHub.Key {
			continue
		}
		takes, err := may(c.ID)
		if err != nil {
			return "", err
		}
		if takes {
			return c.ID, nil
		}
	}
	return "", errUngiven
}
