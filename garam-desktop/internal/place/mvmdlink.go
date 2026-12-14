package place

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/lib/errorx"
)

// linksSince is the release that takes a PC's mvmd link (LINK-1), and
// modelsSince the one that takes a binding of a model key (LINK-6).
const (
	linksSince  = "0.18.0"
	modelsSince = "0.20.0"
)

// LinkMvmd hands the daemon's mvmd provider link: garam's caller of the
// PC's single host and each bot's bindings, which the daemon keeps in
// memory alone (bot ADR 0086), a model key's among them from release
// 0.20.0 (bot ADR 0092). No error it answers quotes the link.
func (c *Client) LinkMvmd(ctx context.Context, link v1alpha1.MvmdLink) error {
	since := linksSince
	for _, bindings := range link.Bindings {
		for _, b := range bindings {
			if b.Model != "" {
				// An earlier daemon refuses a binding with no placeholder.
				since = modelsSince
			}
		}
	}
	if err := c.requires(ctx, since); err != nil {
		return err
	}
	body, err := json.Marshal(link)
	if err != nil {
		return errorx.Wrap(err, "write the mvmd link", errorx.KindInternal)
	}
	path := v1alpha1.Prefix + v1alpha1.MvmdLinkPath
	a, err := sendBody(ctx, http.MethodPut, path, nil, http.Header{"Content-Type": {"application/json"}}, body)
	if err != nil {
		return err
	}
	if a.status != http.StatusNoContent {
		return a.failure(http.MethodPut, path)
	}
	return nil
}

// OnMvmd reports whether the bot name works in a workspace of mvmd.
func (c *Client) OnMvmd(ctx context.Context, name string) (bool, error) {
	bot, err := c.Describe(ctx, name)
	if err != nil {
		return false, err
	}
	return bot.Settings.Environment.Size == KindMvmd.Class(), nil
}
