package account

import "time"

// SetCallLimit makes c give up a call about a page's sharing or
// comments, or one organization's chats, after limit.
func SetCallLimit(c *Client, limit time.Duration) { c.limit = limit }

// SetUploadLimit makes c give up on one file's way up after limit.
func SetUploadLimit(c *Client, limit time.Duration) { c.uploadLimit = limit }
