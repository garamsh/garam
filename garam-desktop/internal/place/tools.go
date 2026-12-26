package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// toolsSince is the release that added the tools the place owner's
// client serves a Bot (VER-3).
const toolsSince = "0.6.0"

// ErrToolNotDeclared is a tool list of an entry the Bot does not
// declare in garam mode (TOOLS-2).
var ErrToolNotDeclared = errorx.New(errorx.KindFailedPrecondition,
	"the Bot declares no garam-mode tool of that name")

// PutTools gives the list of the MCP tools that the Bot bot's
// garam-mode entry tool offers (TOOLS-1).
func (c *Client) PutTools(ctx context.Context, bot, tool string, list v1alpha1.ToolList) error {
	body, err := json.Marshal(list)
	if err != nil {
		return errorx.Wrap(err, "write the tool list", errorx.KindInternal)
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/tools/" + url.PathEscape(tool)
	_, err = c.tools(ctx, http.MethodPut, path, nil, body, http.StatusOK)
	return err
}

// ToolCalls takes the calls of every Bot that no poll has taken, oldest
// first, waiting up to wait, at most v1alpha1.MaxToolCallsWait seconds,
// for one to arrive (CALL-3).
func (c *Client) ToolCalls(ctx context.Context, wait time.Duration) ([]v1alpha1.ToolCall, error) {
	seconds := min(max(int(wait/time.Second), 0), v1alpha1.MaxToolCallsWait)
	query := url.Values{"wait": {strconv.Itoa(seconds)}}
	a, err := c.tools(ctx, http.MethodGet, v1alpha1.Prefix+v1alpha1.ToolCallsPath, query, nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var calls v1alpha1.ToolCalls
	if err := json.Unmarshal(a.body, &calls); err != nil {
		return nil, fmt.Errorf("read the tool calls: %w", err)
	}
	return calls.Calls, nil
}

// AnswerToolCall answers the call id, which the Bot's harness reads as
// MCP's CallToolResult (CALL-5). A call that is no longer open is
// ErrNotFound.
func (c *Client) AnswerToolCall(ctx context.Context, id string, answer v1alpha1.ToolAnswer) error {
	body, err := json.Marshal(answer)
	if err != nil {
		return errorx.Wrap(err, "write the tool answer", errorx.KindInternal)
	}
	path := v1alpha1.Prefix + v1alpha1.ToolCallsPath + "/" + url.PathEscape(id)
	_, err = c.tools(ctx, http.MethodPut, path, nil, body, http.StatusNoContent)
	return err
}

// handoverSince is the release a client says at that another serves the
// tools next (CALL-11).
const handoverSince = "0.39.0"

// HandOverToolCalls has the calls that no poll takes wait a minute for
// the client that serves next, and every poll that waits answered now.
// It is ErrUnsupported for a daemon whose release is before that.
func (c *Client) HandOverToolCalls(ctx context.Context) error {
	if err := c.requires(ctx, handoverSince); err != nil {
		return err
	}
	_, err := c.tools(ctx, http.MethodPost, v1alpha1.Prefix+v1alpha1.ToolHandoverPath, nil, nil, http.StatusNoContent)
	return err
}

func (c *Client) tools(ctx context.Context, method, path string, query url.Values, body []byte,
	expect int) (answer, error) {
	if err := c.requires(ctx, toolsSince); err != nil {
		return answer{}, err
	}
	a, err := sendBody(ctx, method, path, query, nil, body)
	if err != nil {
		return answer{}, err
	}
	if a.status != expect {
		return answer{}, a.failure(method, path)
	}
	return a, nil
}
