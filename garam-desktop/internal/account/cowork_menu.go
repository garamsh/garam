package account

import (
	"context"
	"errors"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

func orgMenu(all *map[string]platformsdk.CoworkMenu, org string) document.CoworkMenu {
	out := document.CoworkMenu{}
	if all == nil {
		return out
	}
	m := (*all)[org]
	for _, list := range []struct {
		from *[]string
		to   *[]string
	}{{m.Order, &out.Order}, {m.Collapsed, &out.Collapsed}, {m.Hidden, &out.Hidden}} {
		if list.from != nil {
			*list.to = *list.from
		}
	}
	out.Favorites = m.Favorites
	return out
}

// OrgMenu is how the signed-in person's menu of an organization stands.
func (c *Client) OrgMenu(ctx context.Context, org string) (document.CoworkMenu, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkMenu{}, err
	}
	resp, err := api.GetMyPreferencesWithResponse(ctx)
	if err != nil {
		return document.CoworkMenu{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.CoworkMenu{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orgMenu(resp.JSON200.Cowork, org), nil
}

// OrgChangeMenu applies p to that menu and answers it as it then
// stands.
func (c *Client) OrgChangeMenu(ctx context.Context, org string, p document.CoworkMenuPatch) (document.CoworkMenu, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkMenu{}, err
	}
	resp, err := api.UpdateMyPreferencesWithResponse(ctx, platformsdk.PreferencesPatch{Cowork: &map[string]platformsdk.CoworkMenu{
		org: {Order: p.Order, Collapsed: p.Collapsed, Hidden: p.Hidden, Favorites: p.Favorites},
	}})
	if err != nil {
		return document.CoworkMenu{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return document.CoworkMenu{}, refusal(resp.HTTPResponse, resp.Body)
	}
	return orgMenu(resp.JSON200.Cowork, org), nil
}

// OrgPreviewMove says what a move would change, and makes none. A
// server from before the question answers that it cannot say.
func (c *Client) OrgPreviewMove(ctx context.Context, org, id, parent, after string) (document.CoworkMoveEffect, error) {
	api, err := c.session.SignedIn(ctx)
	if err != nil {
		return document.CoworkMoveEffect{}, err
	}
	resp, err := api.PreviewCoworkPageMoveWithResponse(ctx, org, id, platformsdk.CoworkPageMove{Parent: optional(parent), After: optional(after)})
	if err != nil {
		return document.CoworkMoveEffect{}, errorx.Wrap(err, unreachable, errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		err := pageRefusal(resp.HTTPResponse, resp.Body)
		var said refused
		if errors.As(err, &said) {
			if code, _, _ := errorx.CodeOf(said.err); code == codeUnsupported {
				return document.CoworkMoveEffect{Unknown: true}, nil
			}
		}
		return document.CoworkMoveEffect{}, err
	}
	return document.CoworkMoveEffect{ChangesAccess: resp.JSON200.ChangesAccess, Stamp: resp.JSON200.Stamp}, nil
}
