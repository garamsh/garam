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
	tools, err := s.toolsOf(ctx, c, t)
	if err != nil {
		return err
	}
	if err := s.checkSubjects(ctx, c, tools, request.Subjects); err != nil {
		return err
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
	for _, tool := range tools {
		if tool.Audience != "" && request.Subjects[tool.Name] == "" {
			return fmt.Errorf("%w: the call carries no subject for the federated tool %q", errWaitingForGateway, tool.Name)
		}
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
	for _, tool := range tools {
		if !tool.Controller {
			continue
		}
		if answer.Tools[tool.Name], err = t.place.Controllers.ControllerToken(ctx, c.bot, c.declared.UID, tool.Name); err != nil {
			return fmt.Errorf("issue the controller-mode tool's token: %w", err)
		}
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
	writeJSON(w, http.StatusOK, answer)
	return nil
}
