package account

import "time"

// SetCallLimit makes c give up a call about a page's sharing or
// comments after limit.
func SetCallLimit(c *Client, limit time.Duration) { c.limit = limit }
