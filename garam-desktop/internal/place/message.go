package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// messagesSince is the release that added messages (VER-3).
const messagesSince = "0.5.0"

// environmentSince is the release that added a message's environment
// (MSG-9, VER-3).
const environmentSince = "0.8.0"

// filesSince is the release that added a message's files (MSG-10,
// VER-3).
const filesSince = "0.12.0"

// The refusals of a message a caller acts on (MSG-1).
var (
	// ErrMessageHeld is a message given under an identifier the Bot was
	// given one under before.
	ErrMessageHeld = errorx.New(errorx.KindAlreadyExists,
		"the Bot was given a message under that identifier")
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

// GiveMessage gives the Bot bot a message under id, its task's
// identifier, and env, the variables its task's harness is given
// (MSG-9), and files, which the daemon puts in the Bot's workspace
// (MSG-10). A daemon before 0.8.0 would drop env and one before 0.12.0
// would drop files, so one is given a message with either not at all:
// ErrUnsupported. No error names a value of env or a file's bytes.
func (c *Client) GiveMessage(ctx context.Context, bot, id, content string, env map[string]string, files []v1alpha1.MessageFile) error {
	if len(env) > 0 {
		if err := agent.CheckEnvironment(env); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if err := c.requires(ctx, environmentSince); err != nil {
			return err
		}
	}
	if len(files) > 0 {
		if err := v1alpha1.CheckFiles(files); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if err := c.requires(ctx, filesSince); err != nil {
			return err
		}
	}
	body, err := json.Marshal(v1alpha1.NewMessage{Content: content, Environment: env, Files: files})
	if err != nil {
		return err
	}
	limit := v1alpha1.MaxBody
	if len(files) > 0 {
		limit = v1alpha1.MaxMessageBody
	}
	if len(body) > limit {
		return fmt.Errorf("%w: the message, its environment and its files pass the daemon's %d bytes", ErrInvalid, limit)
	}
	_, err = c.message(ctx, http.MethodPut, bot, id, body, http.StatusCreated)
	return err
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
