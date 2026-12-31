package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// DefaultEndpoint is the platform a client signs in to where nothing
// names another (ADR-0120).
const DefaultEndpoint = "https://garam.sh"

// refreshAhead is how long before its access token lapses a session
// is refreshed, so a call does not carry a token that lapses in flight.
const refreshAhead = time.Minute

// slowDownStep is what a slow_down adds to the polling interval: five
// seconds, which RFC 8628 §3.5 fixes for the client as for the server.
const slowDownStep = 5 * time.Second

// ParseEndpoint reads raw as an origin: https, or http to a loopback
// address alone, since a session's tokens cross it.
func ParseEndpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", errorx.New(errorx.KindInvalidArgument,
			fmt.Sprintf("endpoint %q is not an origin such as %s", raw, DefaultEndpoint))
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return "", errorx.New(errorx.KindInvalidArgument,
				fmt.Sprintf("endpoint %q is http to a host that is not loopback; a session's tokens would cross it in the clear", raw))
		}
	default:
		return "", errorx.New(errorx.KindInvalidArgument, fmt.Sprintf("endpoint %q is not https", raw))
	}
	return u.Scheme + "://" + u.Host, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// App is what a client says of itself to the platform and to the
// person.
type App struct {
	// Name is what the platform's session list calls a client signed
	// in by the device grant, the host it runs on appended.
	Name string
	// SignIn is what a refusal tells the person to do, such as
	// "run garam login".
	SignIn string
	// Client is the public client the deployment registered the app as
	// (ADR-0340), which signs in by the authorization code and
	// refreshes at the issuer; empty for an app signing in by the
	// device grant.
	Client string
}

// Session is a client's session with one platform endpoint, kept in a
// store.
type Session struct {
	App      App
	Endpoint string
	Store    Store
	HTTP     *http.Client
	Now      func() time.Time
	nonces   nonces
	bots     botTokens
	renewals renewals
	refused  refusals
	// RenewLimit is how long a refresh may take; renewLimit where zero.
	RenewLimit time.Duration
	// SlowDown is what a slow_down adds to the polling interval.
	SlowDown time.Duration
	// Device is what the session opened at the issuer is named, the
	// host name where empty.
	Device string
	// SignInWait is how long an authorization's listener waits for the
	// browser; signInWait where zero.
	SignInWait time.Duration
}

// New is app's session with endpoint kept in the file at path, calling
// through h, or http.DefaultClient where h is nil.
func New(app App, endpoint, path string, h *http.Client) *Session {
	// A nil *http.Client the API client accepts as a doer would panic
	// on its first call.
	if h == nil {
		h = http.DefaultClient
	}
	return &Session{App: app, Endpoint: endpoint, Store: Store{Path: path}, HTTP: h, Now: time.Now, SlowDown: slowDownStep}
}

// APIBase is where the platform's browser API answers under the
// endpoint: behind the console's /api rewrite.
func (s *Session) APIBase() string { return s.Endpoint + "/api" }

// Anonymous is a client of the platform's API presenting no session.
func (s *Session) Anonymous() (*platformsdk.ClientWithResponses, error) {
	client, err := platformsdk.NewClientWithResponses(s.APIBase(), platformsdk.WithHTTPClient(s.HTTP))
	if err != nil {
		return nil, errorx.Wrap(err, "api client")
	}
	return client, nil
}

// SignedIn is a client of the platform's API presenting the session's
// bearer.
func (s *Session) SignedIn(ctx context.Context) (*platformsdk.ClientWithResponses, error) {
	bearer, err := s.Bearer(ctx)
	if err != nil {
		return nil, err
	}
	client, err := platformsdk.NewClientWithResponses(s.APIBase(),
		platformsdk.WithHTTPClient(dropDoer{next: s.HTTP, drop: func() { s.drop(bearer) }}),
		platformsdk.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", "Bearer "+bearer)
			return nil
		}))
	if err != nil {
		return nil, errorx.Wrap(err, "api client")
	}
	return client, nil
}

func (s *Session) notSignedIn() error {
	return errorx.New(errorx.KindUnauthenticated,
		fmt.Sprintf("not signed in to %s; %s", s.Endpoint, s.App.SignIn))
}

// dropApart is the least time between two access tokens dropped for
// being refused, so that a path that refuses every one spends no refresh
// token at each call.
const dropApart = time.Minute

// refusals is when an access token was last dropped.
type refusals struct {
	mu sync.Mutex
	at time.Time
}

// drop forgets an access token that garam refused while it had time
// left, so that the next call renews: the refresh says whether the
// session is over. It is a no-op where the token was renewed since, and
// where the file could not be written the next refusal tries again.
func (s *Session) drop(bearer string) {
	s.refused.mu.Lock()
	defer s.refused.mu.Unlock()
	now := s.Now()
	if now.Sub(s.refused.at) < dropApart {
		return
	}
	dropped := false
	err := s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if e == nil || e.AccessToken != bearer {
			return false, nil
		}
		e.AccessToken, dropped = "", true
		return true, nil
	})
	if dropped && err == nil {
		s.refused.at = now
	}
}

// Ended says whether garam ended the session, which the person did not
// do here, so that they are told why they are asked to sign in.
func (s *Session) Ended() (bool, error) {
	var ended bool
	err := s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		ended = e != nil && e.Ended
		return false, nil
	})
	return ended, err
}

// renewLimit bounds a refresh, which holds the lock every other call of
// the session waits for.
const renewLimit = 30 * time.Second

// renewals are the refreshes under way.
type renewals struct {
	mu     sync.Mutex
	closed bool
	under  sync.WaitGroup
	// given ends where the refreshes under way are given up, which
	// giveUp does.
	given  context.Context
	giveUp context.CancelFunc
}

// until is what ends where the refreshes under way are given up.
func (r *renewals) until() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.given == nil {
		r.given, r.giveUp = context.WithCancel(context.Background())
	}
	return r.given
}

// abandon gives up the refreshes under way, for a session that is being
// forgotten whatever they answer.
func (r *renewals) abandon() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.giveUp != nil {
		r.giveUp()
		r.given, r.giveUp = nil, nil
	}
}

// start counts one more refresh, which under.Done ends, unless ctx
// ended or no more is to start.
func (r *renewals) start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return errorx.Wrap(err, "refresh", errorx.KindUnavailable)
	}
	if r.closed {
		return errorx.New(errorx.KindUnavailable, "the session starts no refresh any more")
	}
	r.under.Add(1)
	return nil
}

// Close has the session start no refresh any more, and returns once one
// under way has ended and its tokens are kept: at once where there is
// none, and after RenewLimit at most. A process calls it before it
// exits, since a refresh token spent whose answer is lost signs the
// person out.
func (s *Session) Close() {
	s.renewals.mu.Lock()
	s.renewals.closed = true
	s.renewals.mu.Unlock()
	s.renewals.under.Wait()
}

// Bearer answers the session's access token, refreshed first where it
// lapses within refreshAhead, and unauthenticated where there is no
// live session. It starts no refresh once ctx ended.
func (s *Session) Bearer(ctx context.Context) (string, error) {
	var access string
	started := false
	defer func() {
		if started {
			s.renewals.under.Done()
		}
	}()
	var over error
	err := s.Store.UpdateContext(ctx, func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		now := s.Now()
		if !e.SignedIn(now) {
			return false, s.notSignedIn()
		}
		if e.AccessToken != "" && now.Add(refreshAhead).Before(e.AccessExpiresAt) {
			access = e.AccessToken
			return false, nil
		}
		if err := s.renewals.start(ctx); err != nil {
			return false, err
		}
		started = true
		if err := s.renew(ctx, e, now); err != nil {
			// garam refused the token: the entry says so from now on.
			// An entry with no device key is refused without asking,
			// since the issuer would answer the same.
			if errorx.IsKind(err, errorx.KindUnauthenticated) {
				e.Ended, e.AccessToken, over = true, "", err
				return true, nil
			}
			return false, err
		}
		access = e.AccessToken
		return true, nil
	})
	if err == nil {
		err = over
	}
	return access, err
}

// renew spends e's refresh token for the next pair and keeps it in e:
// at the issuer for a registered client, at the device grant's token
// endpoint otherwise.
//
// It goes on where ctx ends, renewLimit at most: a refresh token the
// issuer has taken and whose answer is not kept signs the person out.
// Only Disconnect, which forgets the session, gives one up sooner.
func (s *Session) renew(ctx context.Context, e *Entry, now time.Time) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cmp.Or(s.RenewLimit, renewLimit))
	defer cancel()
	defer context.AfterFunc(s.renewals.until(), cancel)()
	if s.App.Client != "" {
		key, err := s.deviceKeyOf(e)
		if err != nil {
			return err
		}
		tokens, err := s.refreshClient(ctx, e.RefreshToken, key)
		if err != nil {
			return err
		}
		keepClient(e, tokens, now)
		return nil
	}
	tokens, err := s.refresh(ctx, e.RefreshToken)
	if err != nil {
		return err
	}
	keep(e, tokens, now)
	return nil
}

// refresh spends a refresh token for the next pair.
func (s *Session) refresh(ctx context.Context, refresh string) (*platformsdk.SessionToken, error) {
	client, err := s.Anonymous()
	if err != nil {
		return nil, err
	}
	resp, err := client.DeviceTokenWithFormdataBodyWithResponse(ctx, platformsdk.DeviceTokenFormdataRequestBody{
		ClientId: platformsdk.DeviceTokenRequestClientIdGaramCli, GrantType: platformsdk.RefreshToken, RefreshToken: &refresh,
	})
	if err != nil {
		return nil, errorx.Wrap(err, "refresh", errorx.KindUnavailable)
	}
	switch {
	case resp.JSON200 != nil:
		return resp.JSON200, nil
	case resp.JSON400 != nil && resp.JSON400.Error == platformsdk.InvalidGrant:
		return nil, s.notSignedIn()
	case resp.JSON400 != nil:
		return nil, errorx.New(errorx.KindInvalidArgument, "the token endpoint refused the refresh: "+string(resp.JSON400.Error))
	default:
		return nil, unexpected(resp.HTTPResponse)
	}
}

// keep writes tokens into e as answered at now.
func keep(e *Entry, t *platformsdk.SessionToken, now time.Time) {
	e.AccessToken, e.AccessExpiresAt = t.AccessToken, now.Add(time.Duration(t.ExpiresIn)*time.Second)
	e.RefreshToken = t.RefreshToken
	e.RefreshExpiresAt = now.Add(time.Duration(t.RefreshTokenExpiresIn) * time.Second)
	e.Ended = false
}

// unexpected is an answer of the token endpoints no other case reads.
// One asking to wait says for how long, in whole minutes rounded up.
func unexpected(resp *http.Response) error {
	seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if resp.StatusCode != http.StatusTooManyRequests || err != nil || seconds <= 0 {
		return errorx.New(errorx.KindUnavailable, "the platform answered "+resp.Status)
	}
	minutes := (seconds + 59) / 60
	unit := "minutes"
	if minutes == 1 {
		unit = "minute"
	}
	return errorx.NewWithCode(errorx.KindUnavailable, "session.try_later",
		fmt.Sprintf("too many requests to the platform; try again in %d %s", minutes, unit),
		map[string]string{"minutes": strconv.Itoa(minutes)})
}

// Person is the GRN of who is signed in, as their sign-in named them:
// empty where nobody is, or where the sign-in did not keep it.
func (s *Session) Person() (string, error) {
	var person string
	err := s.Store.Update(func(f *File) (bool, error) {
		if e := f.Endpoints[s.Endpoint]; e != nil && e.RefreshToken != "" {
			person = e.Person
		}
		return false, nil
	})
	return person, err
}

// KnownAs keeps person as who is signed in, where the sign-in did not
// keep it and garam has since named them.
func (s *Session) KnownAs(person string) error {
	return s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if e == nil || e.RefreshToken == "" || e.Person != "" || person == "" {
			return false, nil
		}
		e.Person = person
		return true, nil
	})
}

// Org is the organization the CLI's `garam orgs use` saved for the
// endpoint, empty where none is.
func (s *Session) Org() (string, error) {
	var org string
	err := s.Store.Update(func(f *File) (bool, error) {
		if e := f.Endpoints[s.Endpoint]; e != nil {
			org = e.Org
		}
		return false, nil
	})
	return org, err
}

// SetOrg saves org as the one later commands act in.
func (s *Session) SetOrg(org string) error {
	return s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if e == nil {
			e = &Entry{}
			f.Endpoints[s.Endpoint] = e
		}
		e.Org = org
		return true, nil
	})
}

// Logout revokes the session and forgets its tokens, keeping the
// saved organization. A session already revoked elsewhere, or none at
// all, is what logout asks for, and is forgotten the same; signedIn
// reports which it was.
func (s *Session) Logout(ctx context.Context) (signedIn bool, err error) {
	client, err := s.SignedIn(ctx)
	switch {
	case errorx.IsKind(err, errorx.KindUnauthenticated):
		return false, s.forget()
	case err != nil:
		return false, err
	}
	resp, err := client.LogoutWithResponse(ctx)
	if err != nil {
		return false, errorx.Wrap(err, "logout", errorx.KindUnavailable)
	}
	// 401 is a session already revoked elsewhere.
	if code := resp.StatusCode(); code != http.StatusNoContent && code != http.StatusUnauthorized {
		return false, unexpected(resp.HTTPResponse)
	}
	return true, s.forget()
}

// Disconnect ends this device's session: it asks the issuer to revoke
// the session, as Logout does, and forgets the tokens and the device
// key whatever the issuer answered, so a device that cannot reach the
// issuer is still cut off here. revoked says the issuer ended the
// session; where it did not, err says why, and the session lapses at
// the issuer on its own. Where ctx ends first, a refresh under way, which
// holds the session, is given up so that forgetting does not wait for it.
func (s *Session) Disconnect(ctx context.Context) (revoked bool, err error) {
	defer context.AfterFunc(ctx, s.renewals.abandon)()
	revoked, err = s.Logout(ctx)
	if err == nil {
		return revoked, nil
	}
	return revoked, errors.Join(err, s.forget())
}

// forget drops this endpoint's tokens, keeping its saved organization.
func (s *Session) forget() error {
	s.bots.reset()
	return s.Store.Update(func(f *File) (bool, error) {
		e := f.Endpoints[s.Endpoint]
		if e == nil {
			return false, nil
		}
		if e.Org == "" {
			delete(f.Endpoints, s.Endpoint)
		} else {
			f.Endpoints[s.Endpoint] = &Entry{Org: e.Org}
		}
		return true, nil
	})
}
