package cloudkey

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"
)

// WithClient has Google asked through client.
func WithClient(ctx context.Context, client *http.Client) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, client)
}
