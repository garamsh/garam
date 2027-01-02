package account

import (
	"context"
	"time"

	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// SetCallLimit makes c give up a call about a page's sharing or
// comments, or one organization's chats, after limit.
func SetCallLimit(c *Client, limit time.Duration) { c.limit = limit }

// SetUploadLimit makes c give up on one file's way up after limit.
func SetUploadLimit(c *Client, limit time.Duration) { c.uploadLimit = limit }

// SetSignOutLimit makes c give up on garam after limit as it signs out.
func SetSignOutLimit(c *Client, limit time.Duration) { c.signOutLimit = limit }

// SetClock has c go by now for how old a list of members is.
func SetClock(c *Client, now func() time.Time) { c.now = now }

// MemberNames is what the members of org are called.
func MemberNames(ctx context.Context, c *Client, org string) map[string]string {
	return c.memberNames(ctx, org)
}

// Quiet has r's stream end once it said nothing for limit.
func Quiet(r Remote, limit time.Duration) Remote {
	r.idle = limit
	return r
}

// BotAPI is the platform as the bot, a GRN, with a token of its own.
func BotAPI(ctx context.Context, c *Client, bot string, scope ...string) (*platformsdk.ClientWithResponses, error) {
	return c.session.BotAPI(ctx, bot, "", scope)
}
