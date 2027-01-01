package workspaceaccess

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// maxTokenLife bounds a session token's life (TOK-1).
const maxTokenLife = time.Hour

// unreadLife is the life answered of every token of a call made while a controller-mode tool could not be
// said served or not: a client writes them again within two thirds of it (TOK-2), and so asks for the
// tools anew. The tokens are valid as long as their issuers made them.
const unreadLife = 90

// tokens answers the session's model key and tool tokens from the issuers, keeping none past the answer,
// and no subject the call carries (TOK-1).
func (s *service) tokens(w http.ResponseWriter, r *http.Request, c caller) error {
	request, err := tokensRequest(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	t, err := s.targetOf(ctx, c)
	if err != nil {
		return err
	}
	// Asked before the tools are read, so a read that lands between the two is not missed.
	unread := t.place.Controllers != nil && t.place.Controllers.Unread(ctx, c.bot, c.declared.UID)
	tools, err := s.toolsOf(ctx, c, t)
	if err != nil {
		return err
	}
	if err := s.withWay(tools); err != nil {
		return err
	}
	if err := s.checkSubjects(ctx, c, tools, request.Subjects); err != nil {
		return err
	}
	if t.place.Boxes != nil {
		return s.placeholders(ctx, w, c, t, tools, request.Subjects, unread)
	}
	model, issuer := t.place.model(), t.place.Tools
	if model == nil || len(tools) > 0 && issuer == nil {
		return errWaitingForGateway
	}
	_, route, err := modelRoutes(ctx, model, c.declared)
	if err != nil {
		return fmt.Errorf("read the place's model routes: %w", err)
	}
	if route == "" {
		return fmt.Errorf("%w: the place takes no model route of the Bot now", errWaitingForGateway)
	}
	if err := subjectsFor(tools, request.Subjects); err != nil {
		return err
	}
	// The Bot's limit is taken before the first call that reaches the provider (LIMIT-1).
	if err := s.botLimits.take(c.declared.UID); err != nil {
		return err
	}
	if _, err := t.place.Provider.Get(ctx, t.name); err != nil {
		return providerError(err)
	}
	answer := access.SessionTokens{Tools: map[string]access.Token{}}
	if answer.Model, err = model.ModelKey(ctx, c.bot, c.declared.UID, route); err != nil {
		return fmt.Errorf("obtain the session's model key: %w", err)
	}
	proxied := slices.DeleteFunc(slices.Clone(tools), func(t PlaceTool) bool { return t.Controller })
	if len(proxied) > 0 {
		issued, err := issuer.ToolTokens(ctx, c.bot, c.declared.UID, proxied, request.Subjects)
		if err != nil {
			return fmt.Errorf("obtain the session's tool tokens: %w", err)
		}
		maps.Copy(answer.Tools, issued)
	}
	err = controllerTokens(tools, answer.Tools, func(tool string) (access.Token, error) {
		return t.place.Controllers.ControllerToken(ctx, c.bot, c.declared.UID, tool)
	})
	if err != nil {
		return err
	}
	life := int64(maxTokenLife / time.Second)
	if answer.Model.Token == "" || answer.Model.ExpiresIn > life || len(answer.Tools) != len(tools) {
		return fmt.Errorf("the issuer answered an empty model key, one past an hour, or not one per tool")
	}
	for _, tool := range tools {
		if token, ok := answer.Tools[tool.Name]; !ok || token.Token == "" || token.ExpiresIn > life {
			return fmt.Errorf("the issuer answered no token for a tool, or one past an hour")
		}
	}
	if unread {
		shorten(&answer)
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// subjectsFor refuses a call whose subjects hold none for a federated tool of tools.
func subjectsFor(tools []PlaceTool, subjects map[string]string) error {
	for _, tool := range tools {
		if tool.Audience != "" && subjects[tool.Name] == "" {
			return fmt.Errorf("%w: the call carries no subject for the federated tool %q", errWaitingForGateway, tool.Name)
		}
	}
	return nil
}

// controllerTokens adds to into the token issue makes of each controller-mode tool of tools.
func controllerTokens(tools []PlaceTool, into map[string]access.Token, issue func(tool string) (access.Token, error)) error {
	for _, tool := range tools {
		if !tool.Controller {
			continue
		}
		token, err := issue(tool.Name)
		if err != nil {
			return fmt.Errorf("issue the controller-mode tool's token: %w", err)
		}
		into[tool.Name] = token
	}
	return nil
}

// shorten answers no token of answer a life above unreadLife.
func shorten(answer *access.SessionTokens) {
	answer.Model.ExpiresIn = min(answer.Model.ExpiresIn, unreadLife)
	for name, token := range answer.Tools {
		token.ExpiresIn = min(token.ExpiresIn, unreadLife)
		answer.Tools[name] = token
	}
}
