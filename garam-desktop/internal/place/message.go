package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// messagesSince is the release that added messages (VER-3).
const messagesSince = "0.5.0"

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
// identifier.
func (c *Client) GiveMessage(ctx context.Context, bot, id, content string) error {
	body, err := newMessage(content)
	if err != nil {
		return err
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
