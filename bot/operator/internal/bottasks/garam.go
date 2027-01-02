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
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
)

// The scopes a call asks its token for: what its routes need and no more (garam root ADR-0377 decision 13).
// message.send is beside task.write only where a task or a question goes to someone new, and beside
// task.read or comment only where a comment mentions someone else. A task's routes take iam:task.* alone:
// a token for iam:document.* opens none (garam root ADR-0475 decision 24).
const (
	scopeRead      = "iam:document.read"
	scopeTaskRead  = "iam:task.read"
	scopeTaskWrite = "iam:task.write"
	scopeWrite     = "iam:document.write"
	scopeComment   = "iam:document.comment"
	scopeSend      = "iam:message.send"
	scopeGroups    = "iam:group.read"
)

// scopeContacts is what reading whom a bot can write to needs: each kind of entry, its teams, whether it may
// be written to and whether it is there (garam-server ADR-0394).
var scopeContacts = []string{
	"iam:org.member-list", "iam:bot.read", scopeGroups, "iam:group.member-list", "iam:presence.read", scopeSend,
}

// scopeSkills is what reading the skills a bot is given needs.
const scopeSkills = "iam:bot.read"

// pageSize is the query that says how many a list answers at most.
const pageSize = "pageSize"

// maxAnswerBytes bounds an answer of garam's read: a page's body is at most 1 MiB, and a list 100 tasks.
const maxAnswerBytes = 8 << 20

var (
	errTokenRefused = errors.New("garam refused this bot a token for that, so nothing was done")
	// errScope is errTokenRefused where garam knows no such action to give a bot a token for.
	errScope      = fmt.Errorf("%w", errTokenRefused)
	errNotReached = errors.New("garam could not be reached, so nothing was done: try again shortly")
	// errUnsure is a task's write garam was sent and answered nothing that settles it, and hubtool.ErrUnsure any
	// other's. It is never sent again here.
	errUnsure = errors.New("it is not known whether it was done: read it again with list_tasks and read_task, " +
		"and send it again only if it was not done")
)

// segment is id as one segment of a path. It refuses an identifier of a call's arguments that would name another route than its own.
func segment(id string) (string, error) {
	if id == "" || id == "." || id == ".." {
		return "", errors.New("that is no identifier garam gave")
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
	// by is who a refusal is said to be of, and unsure what a write nothing settles is told as. Empty is the
	// organization's Cowork and hubtool.ErrUnsure.
	by     string
	unsure error
	// absent is what a garam that serves no such route is told as, nil where every garam does. One of before the
	// route refuses its scope first.
	absent error
	// decided is whether a failure garam itself words says that nothing was done, and within how long garam may
	// take to answer, zero for as long as the client waits.
	decided bool
	within  time.Duration
	// told answers what a refusal of a status is told as instead, and false for one told as any other.
	told func(status int) (error, bool)
	// leftOut is given how many entries of a page garam left out for the mark alone, nil where nobody asks.
	leftOut *int
}

// tokens are the delegated tokens of one tool call of run, by their scope. A tool call that reads many pages
// asks for one token, and the next tool call for another.
type tokens struct {
	run string
	// way is whether the call came by a way.
	way bool
	of  map[string]string
}

// content is an answer that is no JSON, its first maxAnswerBytes.
type content []byte

// send makes c as bot with a token of held, and reads a success's answer into out, nil for an answer of no
// body. A call that writes and may have reached garam answers c.unsure where no answer settles it.
func (s *Service) send(ctx context.Context, bot string, held tokens, c call, out any) error {
	if c.by == "" {
		c.by = "the organization's Cowork"
	}
	if c.unsure == nil {
		c.unsure = hubtool.ErrUnsure
	}
	of := strings.Join(c.scope, " ")
	token, ok := held.of[of]
	if !ok {
		var err error
		token, err = s.token(ctx, bot, held.run, c.scope)
		switch {
		case errors.Is(err, errScope) && c.absent != nil:
			return c.absent
		case err != nil:
			return err
		}
		held.of[of] = token
	}
	var body io.Reader
	if c.body != nil {
		var written bytes.Buffer
		encoder := json.NewEncoder(&written)
		// A call's arguments are bounded, and an escaped < takes six bytes of the bound.
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(c.body); err != nil {
			return fmt.Errorf("write the request: %w", err)
		}
		body = bytes.NewReader(bytes.TrimSuffix(written.Bytes(), []byte("\n")))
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
	client := *s.cfg.HTTP
	if c.within > 0 {
		client.Timeout = c.within
	}
	response, err := client.Do(request)
	if err != nil {
		// The URL of the error holds the call's arguments.
		if failed, ok := errors.AsType[*url.Error](err); ok {
			err = failed.Err
		}
		s.cfg.Log.Warn("garam gave a tool call no answer", "bot", bot, "method", c.method, "error", err)
		// A connection never made reached nobody.
		var op *net.OpError
		if !writes || errors.As(err, &op) && op.Op == "dial" {
			return errNotReached
		}
		return c.unsure
	}
	defer func() { _ = response.Body.Close() }()
	read, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	switch {
	case response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices:
		if c.leftOut != nil {
			// The header is absent where there are none.
			*c.leftOut, _ = strconv.Atoi(response.Header.Get("Garam-Outside-Left-Out"))
		}
		if out == nil {
			return nil
		}
		if raw, ok := out.(*content); ok && err == nil {
			*raw = read
			return nil
		}
		if err != nil || json.Unmarshal(read, out) != nil {
			if writes {
				return c.unsure
			}
			return errors.New("garam's answer could not be read")
		}
		return nil
	default:
		return c.refused(response.StatusCode, read)
	}
}

// refused is what an answer of status that is no success, its body read, is told as.
func (c call) refused(status int, read []byte) error {
	var problem struct {
		Kind   string `json:"kind"`
		Reason string `json:"reason"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(read, &problem)
	// Only a route garam serves answers what it could not find.
	if c.absent != nil && status == http.StatusNotFound && problem.Kind == "" {
		return c.absent
	}
	if c.told != nil {
		if said, ok := c.told(status); ok {
			return said
		}
	}
	why := hubtool.Refused(c.by, status, problem.Reason, problem.Detail)
	// Only a refusal says nothing was written.
	if c.decided && problem.Kind != "" {
		return why
	}
	if c.method != http.MethodGet && (status < http.StatusBadRequest || status >= http.StatusInternalServerError) {
		return fmt.Errorf("%w\n\n%w", why, c.unsure)
	}
	return why
}

// token is bot's delegated token for scope in run, bound to the connector's key. A token is asked for each tool call, so
// a bot garam has switched off is refused at once.
func (s *Service) token(ctx context.Context, bot, run string, scope []string) (string, error) {
	delegated, err := s.cfg.Delegation.Exchange(ctx, bot, run, s.key.public, s.key.thumbprint, s.cfg.Garam, scope)
	var failed *machinetoken.DelegationError
	switch {
	case errors.As(err, &failed) && failed.Code == "invalid_scope":
		return "", errScope
	case errors.As(err, &failed) && failed.Reason == machinetoken.ReasonRunOver:
		return "", hubtool.ErrRunOver
	case errors.As(err, &failed) && failed.Reason == machinetoken.ReasonNoRun:
		return "", hubtool.ErrNoRun
	case errors.As(err, &failed) && failed.Refused():
		return "", errTokenRefused
	case err != nil:
		s.cfg.Log.Warn("a bot's token could not be had for a tool call", "bot", bot, "error", err)
		return "", errNotReached
	}
	return delegated.AccessToken, nil
}
