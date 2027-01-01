package daemon

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// openWay opens the way the request names, or keeps it open, and answers its token of each tool WS-1's
// answer marks way (interface 7's WAY-1).
func (s *accessServer) openWay(w http.ResponseWriter, r *http.Request, c caller) error {
	request, err := wayRequest(r)
	if err != nil {
		return err
	}
	way := r.PathValue("way")
	if err := access.CheckWay(way); err != nil {
		return refuse(http.StatusBadRequest, access.CodeInvalid, err.Error())
	}
	t, err := s.targetOf(c)
	if err != nil {
		return err
	}
	if c.place.Place().Kind != v1alpha1.PlacePC {
		if err := s.spentBot(c); err != nil {
			return err
		}
		return waiting("the place has no issuer of session tokens")
	}
	ws, err := t.provider.Provider.Get(r.Context(), t.name)
	if err != nil {
		return providerError(err)
	}
	tools, err := s.toolsOf(c, ws)
	if err != nil {
		return err
	}
	if err := s.takeBot(c); err != nil {
		return err
	}
	tokens := access.SessionTokens{Tools: map[string]access.Token{}}
	for _, tool := range tools {
		if !tool.Way {
			continue
		}
		token, err := s.tools.issueOf(r.Context(), c, tool.Name, way, request.Run)
		if errors.Is(err, toolproxy.ErrTooManyWays) {
			refused := refuse(http.StatusServiceUnavailable, access.CodeTemporarilyUnavailable, err.Error())
			refused.retry = time.Second
			return refused
		}
		if errors.Is(err, toolproxy.ErrOtherRun) {
			return refuse(http.StatusBadRequest, access.CodeInvalid, err.Error())
		}
		if err != nil {
			return err
		}
		tokens.Tools[tool.Name] = token
	}
	w.Header().Set("Cache-Control", "no-store")
	answer(w, http.StatusOK, tokens)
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
		return access.WayRequest{}, refuse(http.StatusBadRequest, access.CodeInvalid, err.Error())
	}
	return request, nil
}

// endWay ends the way the request names. One that is not open is ended already (WAY-2).
func (s *accessServer) endWay(w http.ResponseWriter, r *http.Request, c caller) error {
	way := r.PathValue("way")
	if err := access.CheckWay(way); err != nil {
		return refuse(http.StatusBadRequest, access.CodeInvalid, err.Error())
	}
	return s.end(w, c, func(g *toolproxy.Controller) { g.EndWay(c.bot.UID, way) })
}

// endWays ends every way of the Bot (WAY-2).
func (s *accessServer) endWays(w http.ResponseWriter, _ *http.Request, c caller) error {
	return s.end(w, c, func(g *toolproxy.Controller) { g.EndWays(c.bot.UID) })
}

// end ends ways of the caller's place. It takes nothing from the Bot's limit, so no limit keeps a way
// open, and asks nothing of the workspace, so one that is gone keeps none open either.
func (s *accessServer) end(w http.ResponseWriter, c caller, end func(*toolproxy.Controller)) error {
	if s.tools != nil {
		g, err := s.tools.controller(c.place)
		if err != nil {
			return err
		}
		end(g)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
