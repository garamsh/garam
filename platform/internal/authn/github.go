package authn

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/oauth2"

	"github.com/garamsh/garam/lib/errorx"
)

// GitHubSubjectPrefix opens the subject of every account GitHub
// asserts. GitHub's numeric user IDs and Google's numeric subjects are
// one flat space without it, so the prefix keeps the two providers'
// accounts apart, and no other provider may assert a subject under it
// (ADR-0226).
const GitHubSubjectPrefix = "github-"

// GitHubConfig configures the GitHub provider: an OAuth App's
// credentials and its callback URL. Web and API default to GitHub's
// own and exist for tests.
type GitHubConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	// Web is GitHub's web origin, which serves the authorization and
	// token endpoints.
	Web string
	// API is GitHub's REST API origin, which answers the user.
	API string
}

const (
	githubWeb = "https://github.com"
	githubAPI = "https://api.github.com"
)

type githubProvider struct {
	oauth2 oauth2.Config
	api    string
}

// NewGitHubProvider constructs the GitHub Provider. GitHub is not an
// OIDC issuer: the authorization code, with PKCE, is exchanged for an
// access token, and the identity is the user the REST API answers
// for that token. It asks for no scope, which reads the public profile
// alone.
func NewGitHubProvider(cfg GitHubConfig) Provider {
	web := strings.TrimRight(cfg.Web, "/")
	if web == "" {
		web = githubWeb
	}
	api := strings.TrimRight(cfg.API, "/")
	if api == "" {
		api = githubAPI
	}
	return &githubProvider{
		oauth2: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint: oauth2.Endpoint{
				AuthURL:   web + "/login/oauth/authorize",
				TokenURL:  web + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		api: api,
	}
}

// Name returns the provider key used in API paths.
func (g *githubProvider) Name() string { return "github" }

// AuthCodeURL returns GitHub's authorization URL with the PKCE S256
// challenge derived from the verifier.
func (g *githubProvider) AuthCodeURL(state, verifier string) string {
	return g.oauth2.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// githubUser is the part of GitHub's user the identity is made of.
type githubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name"`
}

// Exchange trades the authorization code for an access token and reads
// the user it was issued for. The token is used for that one read and
// kept nowhere.
func (g *githubProvider) Exchange(ctx context.Context, code, verifier string) (*Identity, error) {
	token, err := g.oauth2.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, errorx.Wrap(err, "token exchange", errorx.KindUnauthenticated)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.api+"/user", nil)
	if err != nil {
		return nil, errorx.Wrap(err, "github user request")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := g.oauth2.Client(ctx, token).Do(req)
	if err != nil {
		return nil, errorx.Wrap(err, "github user", errorx.KindUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errorx.New(errorx.KindUnauthenticated, "github user: "+resp.Status)
	}
	var u githubUser
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&u); err != nil {
		return nil, errorx.Wrap(err, "github user", errorx.KindUnauthenticated)
	}
	if u.ID <= 0 {
		return nil, errorx.New(errorx.KindUnauthenticated, "github user has no id")
	}
	nickname := u.Name
	if nickname == "" {
		nickname = u.Login
	}
	return &Identity{Subject: GitHubSubjectPrefix + strconv.FormatInt(u.ID, 10), Nickname: nickname}, nil
}
