package workspaceaccess

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
)

// openWay opens the way the request names, or keeps it open, and answers its token of each
// controller-mode tool the place serves the Bot (WAY-1).
func (s *service) openWay(w http.ResponseWriter, r *http.Request, c caller) error {
	request, err := wayRequest(r)
	if err != nil {
		return err
	}
	way := r.PathValue("way")
	if err := access.CheckWay(way); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	ctx := r.Context()
	t, err := s.targetOf(ctx, c)
	if err != nil {
		return err
	}
	// Asked before the tools are read, as tokens asks it.
	unread := t.place.Controllers != nil && t.place.Controllers.Unread(ctx, c.bot, c.declared.UID)
	tools, err := s.toolsOf(ctx, c, t)
	if err != nil {
		return err
	}
	if err := s.withWay(tools); err != nil {
		return err
	}
	if err := s.botLimits.take(c.declared.UID); err != nil {
		return err
	}
	if _, err := t.place.Provider.Get(ctx, t.name); err != nil {
		return providerError(err)
	}
	if err := s.mayOpen(ctx, c, t, way, request.Run); err != nil {
		return err
	}
	answer := access.SessionTokens{Tools: map[string]access.Token{}}
	err = controllerTokens(tools, answer.Tools, func(tool string) (access.Token, error) {
		return t.place.Controllers.WayToken(ctx, c.bot, c.declared.UID, tool, way, request.Run)
	})
	if err != nil {
		return err
	}
	if t.place.Boxes != nil {
		for name, token := range answer.Tools {
			answer.Tools[name] = access.Token{Token: t.place.Boxes.Placeholder(), ExpiresIn: token.ExpiresIn}
		}
	}
	if unread {
		shorten(&answer)
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// wayRequest reads WAY-1's body, which may be absent.
func wayRequest(r *http.Request) (access.WayRequest, error) {
	var request access.WayRequest
	read, err := io.ReadAll(io.LimitReader(r.Body, 4<<10))
	if err == nil && len(bytes.TrimSpace(read)) > 0 {
		err = decodeWhole(bytes.NewReader(read), &request)
	}
	if err == nil && request.Run != "" {
		err = access.CheckRun(request.Run)
	}
	if err != nil {
		return access.WayRequest{}, fmt.Errorf("%w: %w", errInvalid, err)
	}
	return request, nil
}

// endWay ends the way the request names. One that is not open is ended already (WAY-2).
func (s *service) endWay(w http.ResponseWriter, r *http.Request, c caller) error {
	way := r.PathValue("way")
	if err := access.CheckWay(way); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	return s.end(r.Context(), w, c, way, func(issuer ControllerIssuer) { issuer.EndWay(c.declared.UID, way) })
}

// endWays ends every way of the Bot (WAY-2).
func (s *service) endWays(w http.ResponseWriter, r *http.Request, c caller) error {
	return s.end(r.Context(), w, c, "", func(issuer ControllerIssuer) { issuer.EndWays(c.declared.UID) })
}

// end ends way, and every way where it is empty. It takes nothing from the Bot's limit, so that no limit keeps a
// way open.
func (s *service) end(ctx context.Context, w http.ResponseWriter, c caller, way string, end func(ControllerIssuer)) error {
	t, err := s.targetOf(ctx, c)
	if err != nil {
		return err
	}
	if t.place.Controllers != nil {
		end(t.place.Controllers)
	}
	if s.cfg.Engines.keeps(t.provider) {
		if err := s.cfg.Engines.Change.Ended(ctx, engineCall(c, t), way); err != nil {
			return fmt.Errorf("take note of the way's end: %w", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
