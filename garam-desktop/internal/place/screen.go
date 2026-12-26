package place

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// screenSince is the release that added a Bot's screen calls (VER-3).
const screenSince = "0.25.0"

// maxFrameLine bounds one event of a watch. The daemon sends no frame
// over 4 MiB (SCREEN-12), which base64 and the event's JSON bring to
// under 8 MiB: a longer line is no frame and ends the watch, rather than
// being held whole in memory.
const maxFrameLine = 8 << 20

// The refusals of a Bot's screen a caller acts on (SCREEN-4, SCREEN-5, SCREEN-7).
var (
	// ErrScreenHeld is a target the owner took over already.
	ErrScreenHeld = errorx.New(errorx.KindFailedPrecondition,
		"the screen target is taken over already")
	// ErrScreenNotHeld is a target the owner has not taken over, which
	// takes no input and has none to hand back.
	ErrScreenNotHeld = errorx.New(errorx.KindFailedPrecondition,
		"the screen target is not taken over")
	// ErrScreenBusy is a Bot that holds a task, whose profile is not
	// emptied.
	ErrScreenBusy = errorx.New(errorx.KindFailedPrecondition,
		"the Bot holds a task")
)

// ScreenTargets lists the screen targets of the Bot bot with their
// state and whether the owner holds them (SCREEN-1).
func (c *Client) ScreenTargets(ctx context.Context, bot string) ([]v1alpha1.ScreenTarget, error) {
	a, err := c.screen(ctx, http.MethodGet, screenPath(bot, ""), nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var list v1alpha1.ScreenTargets
	if err := json.Unmarshal(a.body, &list); err != nil {
		return nil, fmt.Errorf("read the screen targets: %w", err)
	}
	if list.Targets == nil {
		list.Targets = []v1alpha1.ScreenTarget{}
	}
	return list.Targets, nil
}

// TakeOver takes the target over: the Bot's calls of it answer
// taken-over until HandBack (SCREEN-4).
func (c *Client) TakeOver(ctx context.Context, bot, target string) error {
	_, err := c.screen(ctx, http.MethodPost, screenPath(bot, "/"+url.PathEscape(target)+"/takeover"), nil, http.StatusNoContent)
	return err
}

// HandBack gives the target back to the Bot (SCREEN-4).
func (c *Client) HandBack(ctx context.Context, bot, target string) error {
	_, err := c.screen(ctx, http.MethodPost, screenPath(bot, "/"+url.PathEscape(target)+"/handback"), nil, http.StatusNoContent)
	return err
}

// ScreenInput sends what the owner does at a target they hold
// (SCREEN-5).
func (c *Client) ScreenInput(ctx context.Context, bot, target string, in v1alpha1.ScreenInput) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	_, err = c.screen(ctx, http.MethodPost, screenPath(bot, "/"+url.PathEscape(target)+"/input"), body, http.StatusNoContent)
	return err
}

// ClearProfile empties the target's browser profile, where the Bot
// holds no task (SCREEN-7).
func (c *Client) ClearProfile(ctx context.Context, bot, target string) error {
	_, err := c.screen(ctx, http.MethodPost, screenPath(bot, "/"+url.PathEscape(target)+"/clear-profile"), nil, http.StatusNoContent)
	return err
}

// WatchScreen calls frame with each PNG frame of the target, in order,
// until ctx ends or the daemon closes the stream (SCREEN-3). A frame
// stays on this connection and in the call: it is written nowhere.
func (c *Client) WatchScreen(ctx context.Context, bot, target string, frame func(png []byte)) error {
	if err := c.requires(ctx, screenSince); err != nil {
		return err
	}
	path := screenPath(bot, "/"+url.PathEscape(target)+"/frames")
	socket := v1alpha1.SocketPath()
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	defer transport.CloseIdleConnections()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemon"+path, nil)
	if err != nil {
		return err
	}
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(response.Body, v1alpha1.MaxBody))
		return answer{status: response.StatusCode, body: data}.failure(http.MethodGet, path)
	}
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(make([]byte, 0, 1<<20), maxFrameLine)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var f v1alpha1.ScreenFrame
		if err := json.Unmarshal([]byte(data), &f); err != nil {
			return fmt.Errorf("read a frame: %w", err)
		}
		png, err := base64.StdEncoding.DecodeString(f.PNG)
		if err != nil {
			return fmt.Errorf("read a frame: %w", err)
		}
		frame(png)
	}
	if err := lines.Err(); err != nil && ctx.Err() == nil {
		return fmt.Errorf("read the frames: %w", err)
	}
	return nil
}

func screenPath(bot, suffix string) string {
	return objectPath(v1alpha1.KindBot, bot) + "/screen" + suffix
}

func (c *Client) screen(ctx context.Context, method, path string, body []byte, expect int) (answer, error) {
	if err := c.requires(ctx, screenSince); err != nil {
		return answer{}, err
	}
	a, err := sendBody(ctx, method, path, nil, nil, body)
	if err != nil {
		return answer{}, err
	}
	if a.status != expect {
		return answer{}, a.failure(method, path)
	}
	return a, nil
}
