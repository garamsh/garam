package githubread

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

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/lib/errorx"
)

// API is GitHub's API.
const API = "https://api.github.com"

const (
	answerWait  = 30 * time.Second
	answerLimit = 4 << 20

	jsonAnswer = "application/vnd.github+json"
	diffAnswer = "application/vnd.github.diff"
	rawAnswer  = "application/vnd.github.raw+json"
)

var (
	// errUnshown is an answer that asking again will not change.
	errUnshown = errorx.New(errorx.KindNotFound,
		"GitHub does not show that to the owner's sign-in, or there is nothing there")
	errLater  = errorx.New(errorx.KindUnavailable, "GitHub did not answer; try again later")
	errTooBig = errorx.New(errorx.KindFailedPrecondition, "GitHub's answer is larger than garam reads")
	errNoApp  = errorx.New(errorx.KindNotFound, "GitHub shows no app of that slug")
	// errLimited is a rate limit's refusal.
	errLimited = errorx.New(errorx.KindUnavailable, "GitHub's rate limit is reached")
)

// session is one read's sign-in.
type session struct {
	*service
	connector string
}

// ask makes one request and answers its body, cut where it is longer
// than answerLimit and said so, and the headers of an answer that gave
// one.
func (s session) ask(
	ctx context.Context, method string, path []string, accept string, body []byte, params ...url.Values,
) (got []byte, header http.Header, cut bool, err error) {
	at, err := url.Parse(s.api)
	if err != nil {
		return nil, nil, false, errorx.Wrap(err, "read GitHub's address")
	}
	at = at.JoinPath(path...)
	for _, p := range params {
		at.RawQuery = p.Encode()
	}
	err = s.connectors.WithToken(ctx, s.connector, func(token connectors.Token) error {
		request, err := http.NewRequestWithContext(ctx, method, at.String(), bytes.NewReader(body))
		if err != nil {
			return errorx.Wrap(err, "ask GitHub")
		}
		request.Header.Set("Accept", accept)
		request.Header.Set("Authorization", "Bearer "+string(token))
		answer, err := s.client.Do(request)
		if err != nil {
			return errLater
		}
		defer func() { _ = answer.Body.Close() }()
		if answer.StatusCode != http.StatusOK {
			return s.refusal(answer)
		}
		if got, err = io.ReadAll(io.LimitReader(answer.Body, answerLimit+1)); err != nil {
			return errLater
		}
		if cut = len(got) > answerLimit; cut {
			got = got[:answerLimit]
		}
		header = answer.Header
		return nil
	})
	return got, header, cut, err
}

// refusal is why answer is not one to read.
func (s session) refusal(answer *http.Response) error {
	switch {
	case answer.StatusCode == http.StatusUnauthorized:
		return connectors.ErrSignInAgain
	case limited(answer):
		return s.rateLimited(answer.Header)
	case answer.StatusCode == http.StatusForbidden:
		return errForbidden
	case answer.StatusCode == http.StatusNotFound || answer.StatusCode == http.StatusGone:
		return errUnshown
	case answer.StatusCode == http.StatusConflict:
		// GitHub answers so of the commits of a repository that has none.
		return errEmpty
	case answer.StatusCode == http.StatusNotAcceptable:
		return errTooBig
	case answer.StatusCode >= http.StatusMultipleChoices && answer.StatusCode < http.StatusBadRequest:
		// GitHub redirects the old name of a repository.
		return errMoved
	}
	return errLater
}

// errForbidden is a refusal of this sign-in, which a question of who
// may write reads apart.
var errForbidden = errorx.New(errorx.KindPermissionDenied, "GitHub refuses that to the owner's sign-in")

// limited says whether answer is a rate limit's, which comes as 403 or 429.
func limited(answer *http.Response) bool {
	return answer.StatusCode == http.StatusTooManyRequests ||
		answer.Header.Get("Retry-After") != "" || answer.Header.Get("X-RateLimit-Remaining") == "0"
}

func (s session) rateLimited(answer http.Header) error {
	until := ""
	if seconds, err := strconv.Atoi(answer.Get("Retry-After")); err == nil {
		until = " after " + s.now().Add(time.Duration(seconds)*time.Second).UTC().Format(time.RFC3339)
	} else if reset, err := strconv.ParseInt(answer.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		until = " after " + time.Unix(reset, 0).UTC().Format(time.RFC3339)
	}
	return fmt.Errorf("%w%w", errLimited,
		errorx.New(errorx.KindUnavailable, fmt.Sprintf(": try again%s", until)))
}

// repository is what GitHub has of a repository now.
type repository struct {
	ID      int64  `json:"id"`
	Name    string `json:"full_name"`
	Default string `json:"default_branch"`
}

// find answers what GitHub has for name now.
func (s session) find(ctx context.Context, name string) (repository, error) {
	var found repository
	err := s.read(ctx, &found, of(name), nil)
	if errors.Is(err, errForbidden) {
		err = errUnshown
	}
	if err != nil {
		return repository{}, err
	}
	if found.ID == 0 || checkRepository(found.Name) != nil {
		return repository{}, errLater
	}
	return found, nil
}

// app answers the numbers GitHub has for the app of slug.
func (s session) app(ctx context.Context, slug string) (App, error) {
	var account struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	}
	err := s.read(ctx, &account, []string{"users", slug + "[bot]"}, nil)
	if errors.Is(err, errUnshown) || err == nil && (account.Type != "Bot" || account.ID == 0) {
		return App{}, errNoApp
	}
	if err != nil {
		return App{}, err
	}
	// GitHub shows a private app to its owner alone.
	var app struct {
		ID int64 `json:"id"`
	}
	if err := s.read(ctx, &app, []string{"apps", slug}, nil); err != nil &&
		!errors.Is(err, errUnshown) && !errors.Is(err, errForbidden) {
		return App{}, err
	}
	return App{Slug: slug, Bot: account.ID, ID: app.ID}, nil
}

// query asks one of the fixed queries and reads its data into into. An
// answer that names any error is not read: part of it may be missing.
func (s session) query(ctx context.Context, query string, variables map[string]any, into any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return errorx.Wrap(err, "write GitHub's question")
	}
	got, header, cut, err := s.ask(ctx, http.MethodPost, []string{"graphql"}, jsonAnswer, body)
	if err != nil {
		return err
	}
	if cut {
		return errTooBig
	}
	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type string `json:"type"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(got, &answer); err != nil {
		return errLater
	}
	// The rate limit of this API comes as an answer that names errors.
	if len(answer.Errors) > 0 && header.Get("X-RateLimit-Remaining") == "0" {
		return s.rateLimited(header)
	}
	for _, e := range answer.Errors {
		switch e.Type {
		case "RATE_LIMITED":
			return s.rateLimited(header)
		case "NOT_FOUND", "FORBIDDEN":
			return errUnshown
		}
	}
	if len(answer.Errors) > 0 {
		return errLater
	}
	if err := json.Unmarshal(answer.Data, into); err != nil {
		return errLater
	}
	return nil
}
