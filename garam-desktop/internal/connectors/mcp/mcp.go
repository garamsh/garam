// Package mcp speaks MCP's streamable HTTP transport to a connector's
// server for the hub (ADR-0219 decision 16). A token goes only to the
// server's own origin, every listing or call is bounded in time and in
// the bytes it reads, and no error it answers holds the token.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
)

const (
	// DefaultTimeout bounds a listing or a call, from connecting to the
	// last byte read.
	DefaultTimeout = time.Minute
	// DefaultMaxAnswer bounds the bytes read from the server for one
	// listing or call.
	DefaultMaxAnswer = 8 << 20
	// redirects bounds the redirects within the origin one request
	// follows, as net/http's own policy does.
	redirects = 10
)

// Client is the connectors.Client over MCP's streamable HTTP
// transport. Each listing or call opens its own session and closes it.
type Client struct {
	// Timeout bounds a listing or a call.
	Timeout time.Duration
	// MaxAnswer bounds the bytes a listing or a call reads.
	MaxAnswer int64
}

var _ connectors.Client = Client{}

// New returns the Client with the default bounds.
func New() Client {
	return Client{Timeout: DefaultTimeout, MaxAnswer: DefaultMaxAnswer}
}

// Tools implements connectors.Client.
func (c Client) Tools(ctx context.Context, server string, token connectors.Token) ([]connectors.Tool, error) {
	tools := []connectors.Tool{}
	err := c.session(ctx, server, token, func(ctx context.Context, session *sdk.ClientSession) error {
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			tools = append(tools, connectors.Tool{
				Name: tool.Name, Description: tool.Description, Schema: schema,
				ReadOnly: tool.Annotations != nil && tool.Annotations.ReadOnlyHint,
			})
		}
		return nil
	}, &handover{})
	if err != nil {
		return nil, err
	}
	return tools, nil
}

// errMoreInput is a server that answers a call by asking for more, which
// garam gives to none: the call may have done a part.
var errMoreInput = errors.New("the server asked for more before it would answer")

// Call implements connectors.Client.
func (c Client) Call(
	ctx context.Context, server string, token connectors.Token, call connectors.Call,
) (connectors.Answer, error) {
	var answer connectors.Answer
	var sent handover
	err := c.session(ctx, server, token, func(ctx context.Context, session *sdk.ClientSession) error {
		params := &sdk.CallToolParams{Name: call.Tool}
		if len(call.Arguments) > 0 {
			params.Arguments = call.Arguments
		}
		result, err := session.CallTool(ctx, params)
		if err != nil {
			return err
		}
		if result.NeedsInput() {
			return errMoreInput
		}
		answer, err = answered(result)
		return err
	}, &sent)
	if err != nil && sent.notRun(err) {
		err = errors.Join(connectors.ErrNotSent, err)
	}
	return answer, err
}

// session connects to server, hands the session to use and closes it,
// all within the Timeout and the MaxAnswer.
func (c Client) session(
	ctx context.Context, server string, token connectors.Token,
	use func(context.Context, *sdk.ClientSession) error, sent *handover,
) error {
	endpoint, err := url.Parse(server)
	if err != nil {
		return fmt.Errorf("%w (%v)", connectors.ErrServerURL, err)
	}
	bounded, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	carrier := &carrier{origin: origin(endpoint), token: string(token), base: http.DefaultTransport, sent: sent}
	carrier.left.Store(c.MaxAnswer)
	transport := &sdk.StreamableClientTransport{
		Endpoint: server,
		HTTPClient: &http.Client{
			Transport: carrier, CheckRedirect: redirect, Timeout: c.Timeout,
		},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}
	// A call is sent once: the SDK is not to answer a server and send it
	// again.
	client := sdk.NewClient(&sdk.Implementation{Name: "garam-desktop", Version: "1"},
		&sdk.ClientOptions{MultiRoundTrip: &sdk.MultiRoundTripOptions{Disabled: true}})
	session, err := client.Connect(bounded, transport, nil)
	if err != nil {
		return carrier.failed(ctx, bounded, err)
	}
	err = use(bounded, session)
	// Read before the session ends: what a server answers to that is not
	// what it answered the call.
	if err != nil {
		err = carrier.failed(ctx, bounded, err)
	}
	// The answer is in hand: a session the server fails to end is the
	// server's to expire, and a call that ran is not failed for it.
	_ = session.Close()
	return err
}

// answered reads what a tool answered: its text, and a note of each
// part that is not text, which a bot's model reads.
func answered(result *sdk.CallToolResult) (connectors.Answer, error) {
	parts := make([]string, 0, len(result.Content))
	for _, content := range result.Content {
		parts = append(parts, text(content))
	}
	answer := connectors.Answer{Text: strings.Join(parts, "\n"), Failed: result.IsError}
	if result.StructuredContent != nil {
		structured, err := json.Marshal(result.StructuredContent)
		if err != nil {
			return connectors.Answer{}, err
		}
		answer.Structured = structured
	}
	return answer, nil
}

func text(content sdk.Content) string {
	switch c := content.(type) {
	case *sdk.TextContent:
		return c.Text
	case *sdk.EmbeddedResource:
		if c.Resource == nil {
			return "[an empty resource]"
		}
		if c.Resource.Text != "" {
			return c.Resource.Text
		}
		return fmt.Sprintf("[the resource %s, %d bytes of %s]", c.Resource.URI, len(c.Resource.Blob), c.Resource.MIMEType)
	case *sdk.ResourceLink:
		return fmt.Sprintf("[a link to the resource %s]", c.URI)
	case *sdk.ImageContent:
		return fmt.Sprintf("[an image, %d bytes of %s]", len(c.Data), c.MIMEType)
	case *sdk.AudioContent:
		return fmt.Sprintf("[audio, %d bytes of %s]", len(c.Data), c.MIMEType)
	default:
		return fmt.Sprintf("[a part of type %T]", content)
	}
}

// origin answers u's scheme, host and port, the port its scheme's
// where u names none.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[strings.ToLower(u.Scheme)]
	}
	return strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// failed translates err, which a session of server answered, into the
// connectors error it means, with no trace of the token.
func (c *carrier) failed(caller, bounded context.Context, err error) error {
	switch {
	case caller.Err() != nil:
		return caller.Err()
	case c.redirected.Load():
		return connectors.ErrRedirected
	case c.refused.Load():
		return connectors.ErrSignInAgain
	case c.exceeded.Load():
		return connectors.ErrTooLarge
	case errors.Is(bounded.Err(), context.DeadlineExceeded) || timedOut(err):
		return connectors.ErrTimeout
	}
	var refusal *jsonrpc.Error
	if errors.As(err, &refusal) {
		c.sent.code = refusal.Code
		return fmt.Errorf("%w (%s)", connectors.ErrCallRefused, c.redact(refusal.Message))
	}
	return fmt.Errorf("%w (%s)", connectors.ErrUnreachable, c.redact(err.Error()))
}

func timedOut(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout())
}

// handover is what is known of one tools/call request.
type handover struct {
	// sends counts the requests given to the network, and status is what
	// the last response bore.
	sends  atomic.Int64
	status atomic.Int64
	code   int64
}

// The answers that can only come before a tool runs (ADR-0477 decision
// 7, garam-server).
var (
	refusedStatuses = []int64{400, 401, 403, 404, 405, 413, 415, 422, 429}
	refusedCodes    = []int64{jsonrpc.CodeParseError, jsonrpc.CodeInvalidRequest, jsonrpc.CodeMethodNotFound, jsonrpc.CodeInvalidParams}
)

// notRun says whether the call that failed with err certainly ran no
// tool: its request was never given to the network, or the server
// refused it.
func (h *handover) notRun(err error) bool {
	sends := h.sends.Load()
	if sends > 1 {
		// An earlier one may have run whatever the last was answered.
		return false
	}
	return sends == 0 || slices.Contains(refusedStatuses, h.status.Load()) ||
		errors.Is(err, connectors.ErrCallRefused) && slices.Contains(refusedCodes, h.code)
}
