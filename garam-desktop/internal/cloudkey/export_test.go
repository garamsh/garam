package cloudkey

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/oauth2"
)

// WithClient has Google asked through client.
func WithClient(ctx context.Context, client *http.Client) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, client)
}

// SetSystem has k run as on system, a runtime.GOOS.
func SetSystem(k *Keys, system string) { k.system = system }

// SetLimit bounds the making of a key by limit.
func SetLimit(k *Keys, limit time.Duration) { k.limit = limit }

// Until is when k's key ends.
func Until(k *Keys) time.Time { return k.until }
