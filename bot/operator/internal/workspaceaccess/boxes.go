package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// Boxes keeps a Bot's tokens out of its workspace: the gateway asks the connector for each as a container of
// the Bot's body needs it (bot ADR 0153 decision 11).
type Boxes interface {
	// Placeholder is what is answered in place of each token. It opens nothing.
	Placeholder() string
	// KeepSubjects keeps the Bot of uid's own tokens for its federated tools, by tool name, in place of
	// those kept before. The tool proxy takes one for each token it makes.
	KeepSubjects(uid string, subjects map[string]string)
}

// placeholders answers the session tokens call at a place of Boxes: a placeholder for the model and for each
// tool (TOK-1). No token is made.
func (s *service) placeholders(
	ctx context.Context, w http.ResponseWriter, c caller, t target, tools []PlaceTool, subjects map[string]string, unread bool,
) error {
	if len(tools) > 0 && t.place.Tools == nil {
		return errWaitingForGateway
	}
	if err := subjectsFor(tools, subjects); err != nil {
		return err
	}
	if err := s.botLimits.take(c.declared.UID); err != nil {
		return err
	}
	if _, err := t.place.Provider.Get(ctx, t.name); err != nil {
		return providerError(err)
	}
	t.place.Boxes.KeepSubjects(c.declared.UID, subjects)
	placeholder := access.Token{Token: t.place.Boxes.Placeholder(), ExpiresIn: int64(maxTokenLife / time.Second)}
	answer := access.SessionTokens{Model: placeholder, Tools: make(map[string]access.Token, len(tools))}
	for _, tool := range tools {
		answer.Tools[tool.Name] = placeholder
	}
	// Subjects are kept in memory alone, so a connector that started again is brought them soon.
	if unread || len(subjects) > 0 {
		shorten(&answer)
	}
	writeJSON(w, http.StatusOK, answer)

	return nil
}

// Tool implements Service.
func (s *service) Tool(ctx context.Context, bot Bot, uid, provider, name string) (PlaceTool, bool, error) {
	tools, unread, err := s.placeTools(ctx, bot, uid, provider)
	if err != nil {
		return PlaceTool{}, false, err
	}
	at := slices.IndexFunc(tools, func(t PlaceTool) bool { return t.Name == name })
	switch {
	case at >= 0:
		return tools[at], true, nil
	case unread:
		return PlaceTool{}, false, errToolsUnread
	}

	return PlaceTool{}, false, nil
}

// Endpoints implements Service.
func (s *service) Endpoints(ctx context.Context, bot Bot, uid, provider string) ([]access.Tool, error) {
	tools, unread, err := s.placeTools(ctx, bot, uid, provider)
	switch {
	case err != nil:
		return nil, err
	case unread:
		return nil, errToolsUnread
	}
	endpoints := make([]access.Tool, 0, len(tools))
	for _, tool := range tools {
		endpoints = append(endpoints, access.Tool{Name: tool.Name, URL: toolURL(s.cfg.Places[provider], tool)})
	}

	return endpoints, nil
}

var errToolsUnread = errors.New("the Bot's controller-mode tools are not read yet")

// placeTools are the tools WS-1 answers the Bot of uid at the place provider, and whether the place's own of
// them are still to be read.
func (s *service) placeTools(ctx context.Context, bot Bot, uid, provider string) ([]PlaceTool, bool, error) {
	place, ok := s.cfg.Places[provider]
	if !ok {
		return nil, false, fmt.Errorf("the connector runs no place %q", provider)
	}
	declared, err := s.declared(ctx, bot)
	switch {
	case errors.Is(err, errUnknownBot):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case declared.UID != uid || declared.NotFromGaram:
		return nil, false, nil
	}
	// Asked before the tools are read, as tokens asks it.
	unread := place.Controllers != nil && place.Controllers.Unread(ctx, bot, uid)
	tools, err := s.toolsOf(ctx, caller{bot: bot, declared: declared}, target{provider: provider, place: place})

	return tools, unread, err
}
