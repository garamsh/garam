package place

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// messagesSince is the release that added messages (VER-3).
const messagesSince = "0.5.0"

// filesSince is the release that added a message's files (MSG-10,
// VER-3).
const filesSince = "0.12.0"

// suggestSince is the release that added a message's suggestion (MSG-14,
// VER-3).
const suggestSince = "0.40.0"

// converseSince is the release that has a Bot go on with a message's
// conversation (MSG-16, VER-3).
const converseSince = "0.46.0"

// sandboxOnlySince is the release that keeps a message to a sandbox
// (MSG-17, VER-3).
const sandboxOnlySince = "0.53.0"

// screenConfirmedSince is the release where a message confirms the
// screen's use for its task (MSG-19, VER-3).
const screenConfirmedSince = "0.66.0"

// maxBusyWaits is how many times a message is given again after the
// daemon answered 503 or 429, and maxBusyWait the longest wait between
// two (T-9). The daemon answers so when it is reading other large
// messages (T-7).
const (
	maxBusyWaits = 3
	maxBusyWait  = 10 * time.Second
)

// The refusals of a message a caller acts on (MSG-1).
var (
	// ErrMessageHeld is a message given under an identifier the Bot was
	// given one under before.
	ErrMessageHeld = errorx.New(errorx.KindAlreadyExists,
		"the Bot was given a message under that identifier")
	// ErrMessageNotDone is a message whose task runs.
	ErrMessageNotDone = errorx.New(errorx.KindFailedPrecondition,
		"the message's task has not ended")
	// ErrInvalid is a request the daemon will never admit.
	ErrInvalid = errorx.New(errorx.KindInvalidArgument,
		"the daemon refuses the request")
)

// MessageFits says whether the daemon reads the whole request that
// gives content. Its limit is on the encoded body, where one byte of
// text takes up to six.
func MessageFits(content string) bool {
	body, err := newMessage(content)
	return err == nil && len(body) <= v1alpha1.MaxBody
}

func newMessage(content string) ([]byte, error) {
	return json.Marshal(v1alpha1.NewMessage{Content: content})
}

// GiveMessage gives the Bot bot the message given under id, its task's
// identifier. It gives no environment (MSG-9): no secret reaches a bot
// as a variable, only as a stand-in the PC's egress gateway or the hub
// puts the value in for (ADR-0324). A daemon before 0.12.0 would drop
// files, so one is given a message with files not at all:
// ErrUnsupported. No error names a file's bytes. A daemon before 0.40.0
// is not asked for a suggestion (MSG-14), and one before 0.46.0 is given
// the message as a conversation of its own (MSG-16). One before 0.53.0 is
// given a message for a sandbox alone not at all, as it would run it
// without one (MSG-17): ErrUnsupported. A daemon before 0.66.0 is given
// no confirmation of the screen (MSG-19).
func (c *Client) GiveMessage(ctx context.Context, bot, id string, given v1alpha1.NewMessage) error {
	given.Environment = nil
	if len(given.Files) > 0 {
		if err := v1alpha1.CheckFiles(given.Files); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if err := c.CarriesFiles(ctx); err != nil {
			return err
		}
	}
	if given.SandboxOnly {
		if err := c.requires(ctx, sandboxOnlySince); err != nil {
			return err
		}
	}
	if given.ScreenConfirmed {
		var err error
		if given.ScreenConfirmed, err = c.has(ctx, screenConfirmedSince); err != nil {
			return err
		}
	}
	if given.Suggest {
		var err error
		if given.Suggest, err = c.has(ctx, suggestSince); err != nil {
			return err
		}
	}
	if given.Conversation != "" {
		continues, err := c.Converses(ctx)
		if err != nil {
			return err
		}
		if !continues {
			given.Conversation, given.Earlier = "", ""
		}
	}
	body, err := json.Marshal(given)
	if err != nil {
		return err
	}
	limit := v1alpha1.MaxBody
	if len(given.Files) > 0 {
		limit = v1alpha1.MaxMessageBody
	}
	if len(body) > limit && given.Earlier != "" {
		// The message itself is taken without what was said before it.
		given.Earlier = ""
		if body, err = json.Marshal(given); err != nil {
			return err
		}
	}
	if len(body) > limit {
		return fmt.Errorf("%w: the message and its files pass the daemon's %d bytes", ErrInvalid, limit)
	}
	if err := c.requires(ctx, messagesSince); err != nil {
		return err
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/messages/" + url.PathEscape(id)
	for waited := 0; ; waited++ {
		a, err := sendBody(ctx, http.MethodPut, path, nil, nil, body)
		if err != nil {
			return err
		}
		if a.status == http.StatusCreated {
			return nil
		}
		busy := a.status == http.StatusServiceUnavailable || a.status == http.StatusTooManyRequests
		if !busy || waited == maxBusyWaits {
			return a.failure(http.MethodPut, path)
		}
		wait := min(max(a.retryAfter, time.Second), maxBusyWait)
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// has reports whether the daemon is of the release since or later.
func (c *Client) has(ctx context.Context, since string) (bool, error) {
	err := c.requires(ctx, since)
	if errors.Is(err, ErrUnsupported) {
		return false, nil
	}
	return err == nil, err
}

// Converses reports whether the daemon has a Bot go on with a message's
// conversation (MSG-16).
func (c *Client) Converses(ctx context.Context) (bool, error) {
	return c.has(ctx, converseSince)
}

// CarriesFiles is nil where the daemon takes a message's files, and an
// ErrUnsupported where it is older than filesSince; a daemon that
// cannot be asked is that call's own error.
func (c *Client) CarriesFiles(ctx context.Context) error {
	return c.requires(ctx, filesSince)
}

// Message reads the message id of the Bot bot.
func (c *Client) Message(ctx context.Context, bot, id string) (v1alpha1.Message, error) {
	var message v1alpha1.Message
	a, err := c.message(ctx, http.MethodGet, bot, id, nil, http.StatusOK)
	if err != nil {
		return message, err
	}
	if err := json.Unmarshal(a.body, &message); err != nil {
		return message, fmt.Errorf("read the message: %w", err)
	}
	return message, nil
}

// TakeMessage takes a done message, which the daemon then holds no
// longer.
func (c *Client) TakeMessage(ctx context.Context, bot, id string) error {
	_, err := c.message(ctx, http.MethodDelete, bot, id, nil, http.StatusNoContent)
	return err
}

// forgetSince is the release that removes a message's records (MSG-13,
// VER-3).
const forgetSince = "0.32.0"

// ForgetMessages removes what the daemon and the Bot's workspaces keep
// of the messages ids and their tasks, and answers what keeps a record
// still, the zero value where nothing is left. One request takes at most
// v1alpha1.MaxForgotten of them.
func (c *Client) ForgetMessages(ctx context.Context, bot string, ids []string) (v1alpha1.MessageForgotten, error) {
	var kept v1alpha1.MessageForgotten
	if err := c.requires(ctx, forgetSince); err != nil {
		return kept, err
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/forget-messages"
	for batch := range slices.Chunk(ids, v1alpha1.MaxForgotten) {
		body, err := json.Marshal(v1alpha1.ForgetMessages{IDs: batch})
		if err != nil {
			return kept, fmt.Errorf("write what to forget: %w", err)
		}
		a, err := sendBody(ctx, http.MethodPost, path, nil, nil, body)
		if err != nil {
			return kept, err
		}
		switch a.status {
		case http.StatusNoContent:
		case http.StatusOK:
			var forgotten v1alpha1.MessageForgotten
			if err := json.Unmarshal(a.body, &forgotten); err != nil {
				return kept, fmt.Errorf("read what was forgotten: %w", err)
			}
			kept = v1alpha1.MessageForgotten{
				KeptBy:  forgotten.KeptBy,
				Missing: cmp.Or(forgotten.Missing, kept.Missing),
				Retries: forgotten.Retries || kept.Retries,
			}
		default:
			return kept, a.failure(http.MethodPost, path)
		}
	}
	return kept, nil
}

func (c *Client) message(ctx context.Context, method, bot, id string, body []byte, expect int) (answer, error) {
	if err := c.requires(ctx, messagesSince); err != nil {
		return answer{}, err
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/messages/" + url.PathEscape(id)
	a, err := sendBody(ctx, method, path, nil, nil, body)
	if err != nil {
		return answer{}, err
	}
	if a.status != expect {
		return answer{}, a.failure(method, path)
	}
	return a, nil
}

// stepsSince is the release that added a message's steps and its stop
// (STEPS-1, STEPS-4, VER-3).
const stepsSince = "0.41.0"

// MessageSteps answers the steps of the Bot bot's message id that
// changed after the revision after, all of them where after is 0, and
// holds for none (STEPS-1). The read keeps the message's task watched
// for a while, so a running step's output is reported (STEPS-3). A
// daemon before 0.41.0 has none: ErrUnsupported.
func (c *Client) MessageSteps(ctx context.Context, bot, id string, after int64) (v1alpha1.Steps, error) {
	var steps v1alpha1.Steps
	if err := c.requires(ctx, stepsSince); err != nil {
		return steps, err
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/messages/" + url.PathEscape(id) + "/steps"
	query := url.Values{"after": {strconv.FormatInt(after, 10)}, "wait": {"0"}}
	a, err := sendBody(ctx, http.MethodGet, path, query, nil, nil)
	if err != nil {
		return steps, err
	}
	if a.status != http.StatusOK {
		return steps, a.failure(http.MethodGet, path)
	}
	if err := json.Unmarshal(a.body, &steps); err != nil {
		return steps, fmt.Errorf("read the message's steps: %w", err)
	}
	return steps, nil
}

// StopMessage stops the Bot bot's message id: one that waits never
// begins, and the task of one that runs is ended (STEPS-4). The Bot and
// its other messages go on. A daemon before 0.41.0 stops none:
// ErrUnsupported.
func (c *Client) StopMessage(ctx context.Context, bot, id string) error {
	if err := c.requires(ctx, stepsSince); err != nil {
		return err
	}
	path := objectPath(v1alpha1.KindBot, bot) + "/messages/" + url.PathEscape(id) + "/stop"
	a, err := sendBody(ctx, http.MethodPost, path, nil, nil, nil)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodPost, path)
	}
	return nil
}
