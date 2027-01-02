package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// enginesSince is the release of a place that fetches engines
// (ENGINE-1).
const enginesSince = "0.68.0"

// FetchableEngines answers the engines the place fetches from their
// makers, and nil where it fetches none.
func (c *Client) FetchableEngines(ctx context.Context) ([]v1alpha1.Engine, error) {
	if err := c.requires(ctx, enginesSince); err != nil {
		return nil, err
	}
	path := v1alpha1.Prefix + "/engines"
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	// ENGINE-1: a place that fetches none serves no such route.
	if a.status == http.StatusNotFound {
		return nil, nil
	}
	if a.status != http.StatusOK {
		return nil, a.failure(http.MethodGet, path)
	}
	var listed struct {
		Items []v1alpha1.Engine `json:"items"`
	}
	if err := json.Unmarshal(a.body, &listed); err != nil {
		return nil, fmt.Errorf("read the engines: %w", err)
	}
	return listed.Items, nil
}

// FetchEngine has the place start fetching harness's engine. It does not
// wait for it (ENGINE-4).
func (c *Client) FetchEngine(ctx context.Context, harness string) error {
	return c.engineCall(ctx, harness, "download")
}

// StopFetchingEngine ends a fetch of harness's engine that runs
// (ENGINE-4).
func (c *Client) StopFetchingEngine(ctx context.Context, harness string) error {
	return c.engineCall(ctx, harness, "cancel")
}

func (c *Client) engineCall(ctx context.Context, harness, verb string) error {
	if err := c.requires(ctx, enginesSince); err != nil {
		return err
	}
	path := v1alpha1.Prefix + "/engines/" + url.PathEscape(harness) + "/" + verb
	a, err := send(ctx, http.MethodPost, path, nil)
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return a.failure(http.MethodPost, path)
	}
	return nil
}
