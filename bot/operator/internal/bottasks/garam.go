package bottasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

// The scopes a call asks its token for: what its routes need and no more (garam root ADR-0377 decision 13).
// message.send is beside write only where a task or a question goes to someone new.
const (
	scopeRead  = "iam:document.read"
	scopeWrite = "iam:document.write"
	scopeSend  = "iam:message.send"
)

// maxAnswerBytes bounds an answer of garam's read: a page's body is at most 1 MiB, and a list 100 tasks.
const maxAnswerBytes = 8 << 20

var (
	errNotReached = errors.New("garam could not be reached, so nothing was done: try again shortly")
	// errUnsure is a write garam was sent and answered nothing that settles it. It is never sent again here.
	errUnsure = errors.New("it is not known whether it was done: read it again with list_tasks and read_task, " +
		"and send it again only if it was not done")
)

// segment is id as one segment of a path. It refuses an identifier of a call's arguments that would name another route than its own.
func segment(id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("that is no identifier of a task or a question")
	}
	return url.PathEscape(id), nil
}

// call is one request of a bot at garam.
type call struct {
	method string
	// path is below garam's identifier, its segments escaped, and query what follows it.
	path  string
	query url.Values
	scope []string
	body  any
}

// send makes c as bot and reads a success's answer into out. A call that writes and may have reached garam
// answers errUnsure where no answer settles it.
func (s *Service) send(ctx context.Context, bot string, c call, out any) error {
	token, err := s.token(ctx, bot, c.scope)
	if err != nil {
		return err
	}
	var body io.Reader
	if c.body != nil {
		written, err := json.Marshal(c.body)
		if err != nil {
			return fmt.Errorf("write the request: %w", err)
		}
		body = bytes.NewReader(written)
	}
	at := strings.TrimRight(s.cfg.Garam, "/") + c.path
	proof, err := s.key.proof(c.method, at, token, s.cfg.Now())
	if err != nil {
		return err
	}
	if len(c.query) > 0 {
		at += "?" + c.query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, c.method, at, body)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}
	request.Header.Set("Authorization", "DPoP "+token)
	request.Header.Set("DPoP", proof)
	if c.body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	writes := c.method != http.MethodGet
	response, err := s.cfg.HTTP.Do(request)
	if err != nil {
		s.cfg.Log.Warn("garam gave a task call no answer", "bot", bot, "method", c.method, "error", err)
		// A connection never made reached nobody.
		var op *net.OpError
		if !writes || errors.As(err, &op) && op.Op == "dial" {
			return errNotReached
		}
		return errUnsure
	}
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	switch {
	case response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices:
		if err != nil || json.Unmarshal(read, out) != nil {
			if writes {
				return errUnsure
			}
			return errors.New("garam's answer could not be read")
		}
		return nil
	default:
		var problem struct {
			Reason string `json:"reason"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(read, &problem)
		why := refused(response.StatusCode, problem.Reason, problem.Detail)
		// Only a refusal says nothing was written.
		if writes && (response.StatusCode < http.StatusBadRequest || response.StatusCode >= http.StatusInternalServerError) {
			return fmt.Errorf("%w\n\n%w", why, errUnsure)
		}
		return why
	}
}

// token is bot's delegated token for scope, bound to the connector's key. A token is asked for each call, so
// a bot garam has switched off is refused at once.
func (s *Service) token(ctx context.Context, bot string, scope []string) (string, error) {
	delegated, err := s.cfg.Delegation.Exchange(ctx, bot, s.key.public, s.key.thumbprint, s.cfg.Garam, scope)
	var failed *machinetoken.DelegationError
	switch {
	case errors.As(err, &failed) && failed.Refused():
		return "", errors.New("garam refused this bot a token for that, so nothing was done")
	case err != nil:
		s.cfg.Log.Warn("a bot's token could not be had for a task call", "bot", bot, "error", err)
		return "", errNotReached
	}
	return delegated.AccessToken, nil
}
