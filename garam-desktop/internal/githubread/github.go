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
	// errLimited is a rate limit's refusal.
	errLimited = errorx.New(errorx.KindUnavailable, "GitHub's rate limit is reached")
)

// session is one read's sign-in.
type session struct {
	*service
	connector string
}

// ask makes one request and answers its body, cut where it is longer
// than answerLimit and said so.
func (s session) ask(
	ctx context.Context, method string, path []string, accept string, body []byte, params ...url.Values,
) (got []byte, cut bool, err error) {
	at, err := url.Parse(s.api)
	if err != nil {
		return nil, false, errorx.Wrap(err, "read GitHub's address")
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
		return nil
	})
	return got, cut, err
}

// refusal is why answer is not one to read.
func (s session) refusal(answer *http.Response) error {
	switch {
	case answer.StatusCode == http.StatusUnauthorized:
		return connectors.ErrSignInAgain
	case limited(answer):
		return s.rateLimited(answer.Header)
	case answer.StatusCode >= http.StatusInternalServerError:
		return errLater
	case answer.StatusCode == http.StatusForbidden:
		return errForbidden
	}
	return errUnshown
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

// query asks one of the fixed queries and reads its data into into. An
// answer that names any error is not read: part of it may be missing.
func (s session) query(ctx context.Context, query string, variables map[string]any, into any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return errorx.Wrap(err, "write GitHub's question")
	}
	got, cut, err := s.ask(ctx, http.MethodPost, []string{"graphql"}, jsonAnswer, body)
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
	for _, e := range answer.Errors {
		switch e.Type {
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
