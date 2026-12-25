package account

import (
	"context"

	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// memoryPage reads a page of a bot's memory the platform answered.
func memoryPage(p platformsdk.CoworkPage) registeredbot.MemoryPage {
	out := registeredbot.MemoryPage{
		ID: p.Id, Title: p.Title, Version: p.Version,
		Canvas: p.Kind == platformsdk.CoworkPageKindCanvas,
		Held: p.File != nil || len(p.Properties) > 0 || len(p.Sheet.Properties) > 0 ||
			p.Sheet.OwnProperties != nil && len(*p.Sheet.OwnProperties) > 0 ||
			p.Sheet.Template != nil && *p.Sheet.Template != "" || len(p.Sheet.Views) > 0 ||
			p.Kind == platformsdk.CoworkPageKindFile || p.Kind == platformsdk.CoworkPageKindChatRoom,
	}
	if p.Body != nil {
		out.Body = *p.Body
	}
	return out
}

// MemoryPages implements registeredbot.Platform.
func (p RegisteredBots) MemoryPages(ctx context.Context, org, slug, parent string) ([]registeredbot.MemoryPage, error) {
	api, err := p.bot(ctx, org, slug, actionDocumentRead)
	if err != nil {
		return nil, err
	}
	params := &platformsdk.ListCoworkMemoryPagesParams{}
	if parent != "" {
		params.Parent = &parent
	}
	resp, err := api.ListCoworkMemoryPagesWithResponse(ctx, org, slug, params)
	if err != nil {
		return nil, errorx.Wrap(err, "list the bot's memory", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	out := make([]registeredbot.MemoryPage, len(resp.JSON200.Pages))
	for i, page := range resp.JSON200.Pages {
		out[i] = memoryPage(page)
	}
	return out, nil
}

// MemoryPage implements registeredbot.Platform.
func (p RegisteredBots) MemoryPage(ctx context.Context, org, slug, id string) (registeredbot.MemoryPage, error) {
	api, err := p.bot(ctx, org, slug, actionDocumentRead)
	if err != nil {
		return registeredbot.MemoryPage{}, err
	}
	resp, err := api.GetCoworkMemoryPageWithResponse(ctx, org, slug, id)
	if err != nil {
		return registeredbot.MemoryPage{}, errorx.Wrap(err, "read the bot's memory", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return registeredbot.MemoryPage{}, refusal(resp.HTTPResponse, resp.Body)
	}
	if resp.JSON200.Id != id {
		return registeredbot.MemoryPage{}, errorx.New(errorx.KindUnavailable, "the organization answered another page")
	}
	page := memoryPage(*resp.JSON200)
	// A body left out would be written here as empty and deleted there.
	if resp.JSON200.Body == nil && !page.Held {
		return registeredbot.MemoryPage{}, errorx.New(errorx.KindUnavailable,
			"the organization answered a page without its text")
	}
	return page, nil
}

// ForgetMoved implements registeredbot.Platform.
func (p RegisteredBots) ForgetMoved(ctx context.Context, org, slug string, moved []registeredbot.MovedPage) ([]string, error) {
	api, err := p.bot(ctx, org, slug, actionDocumentWrite)
	if err != nil {
		return nil, err
	}
	var body platformsdk.MovedMemory
	if err := convert(struct {
		Pages []registeredbot.MovedPage `json:"pages"`
	}{moved}, &body); err != nil {
		return nil, err
	}
	resp, err := api.ForgetMovedMemoryWithResponse(ctx, org, slug, body)
	if err != nil {
		return nil, errorx.Wrap(err, "say which memory was brought over", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return nil, refusal(resp.HTTPResponse, resp.Body)
	}
	return resp.JSON200.Kept, nil
}

// Memories implements registeredbot.Platform.
func (p RegisteredBots) Memories(ctx context.Context, page string) (registeredbot.LeftMemories, error) {
	out := registeredbot.LeftMemories{Pages: []registeredbot.LeftMemory{}}
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return out, err
	}
	params := &platformsdk.ListMyBotMemoriesParams{}
	if page != "" {
		params.PageToken = &page
	}
	resp, err := api.ListMyBotMemoriesWithResponse(ctx, params)
	if err != nil {
		return out, errorx.Wrap(err, "list the memory of your bots", errorx.KindUnavailable)
	}
	if resp.JSON200 == nil {
		return out, refusal(resp.HTTPResponse, resp.Body)
	}
	for _, m := range resp.JSON200.Pages {
		out.Pages = append(out.Pages, registeredbot.LeftMemory{
			ID: m.Id, Organization: contactName(m.Organization), Bot: contactName(m.Bot), Path: m.Path,
			Title: m.Title, Body: m.Body, ChangedAt: m.ChangedAt,
		})
	}
	if resp.JSON200.NextPageToken != nil {
		out.Next = *resp.JSON200.NextPageToken
	}
	return out, nil
}

// DeleteMemory implements registeredbot.Platform.
func (p RegisteredBots) DeleteMemory(ctx context.Context, id string) error {
	api, err := p.Client.session.SignedIn(ctx)
	if err != nil {
		return err
	}
	resp, err := api.DeleteMyBotMemoryWithResponse(ctx, id)
	if err != nil {
		return errorx.Wrap(err, "delete the memory", errorx.KindUnavailable)
	}
	if resp.HTTPResponse.StatusCode/100 != 2 {
		return refusal(resp.HTTPResponse, resp.Body)
	}
	return nil
}
