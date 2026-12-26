package reference

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// referenceFrame is the frame the reference streams: a PNG of one transparent pixel, which stands in for a
// browser's tab (SCREEN-3).
var referenceFrame = base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDAT\x08\x1dc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x9a\xa0\xa0\x00\x00\x00\x00IEND\xaeB`\x82"))

// frameEvery is how often the reference sends a frame; SCREEN-3 says about a second, and a client's wait
// for the second is not what a conformance case measures.
const frameEvery = 50 * time.Millisecond

// ownerScreen serves h to the uids the place names as its owner's alone (SCREEN-2).
func ownerScreen(owners []int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			fail(w, http.StatusForbidden, v1alpha1.ErrScreenForbidden, "the screen is the place owner's")
			return
		}
		h(w, r)
	}
}

// screenTargetsLocked is the screen targets the Bot's object declares on (SCREEN-1). s.mu is held. ok is
// false where the Bot is not held.
func (s *Server) screenTargetsLocked(bot string) (targets []declaration.ScreenTarget, ok bool) {
	o, ok := s.objects[v1alpha1.KindBot+"/"+bot]
	if !ok {
		return nil, false
	}
	var spec struct {
		ScreenTargets []declaration.ScreenTarget `json:"screenTargets"`
	}
	if err := json.Unmarshal(o.spec, &spec); err != nil {
		return nil, true
	}
	for _, t := range spec.ScreenTargets {
		if t.Enabled {
			targets = append(targets, t)
		}
	}

	return targets, true
}

// screenForbiddenLocked reports whether the Bot's declaration lists the browser connector among those the place
// forbids it (SCREEN-11). s.mu is held.
func (s *Server) screenForbiddenLocked(bot string) bool {
	o, ok := s.objects[v1alpha1.KindBot+"/"+bot]
	if !ok {
		return false
	}
	for _, c := range strings.Split(o.value.GetAnnotations()[v1alpha1.ForbidAnnotation], ",") {
		if strings.TrimSpace(c) == v1alpha1.ScreenConnector {
			return true
		}
	}

	return false
}

// screenAllowed answers 409 screen_stopped where the place's decision refuses the target (SCREEN-11).
func (s *Server) screenAllowed(w http.ResponseWriter, bot string) bool {
	s.mu.Lock()
	forbidden := s.screenForbiddenLocked(bot)
	s.mu.Unlock()
	if forbidden {
		fail(w, http.StatusConflict, v1alpha1.ErrScreenStopped, "the place's decision refuses the target")
	}

	return !forbidden
}

// screenTarget checks the route's Bot and target, and answers whether the target is held.
func (s *Server) screenTarget(w http.ResponseWriter, r *http.Request) (key string, held, ok bool) {
	bot, target := r.PathValue("name"), r.PathValue("target")
	s.mu.Lock()
	defer s.mu.Unlock()
	targets, found := s.screenTargetsLocked(bot)
	if !found {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return "", false, false
	}
	for _, t := range targets {
		if t.Kind == target {
			key = bot + "/" + target
			return key, s.held[key], true
		}
	}
	fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the Bot has no such screen target on")

	return "", false, false
}

func (s *Server) listScreen(w http.ResponseWriter, r *http.Request) {
	bot := r.PathValue("name")
	s.mu.Lock()
	targets, found := s.screenTargetsLocked(bot)
	out := v1alpha1.ScreenTargets{Targets: []v1alpha1.ScreenTarget{}}
	for _, t := range targets {
		key := bot + "/" + t.Kind
		state := v1alpha1.ScreenReady
		if s.held[key] {
			state = v1alpha1.ScreenRunning
		}
		if s.screenForbiddenLocked(bot) {
			state = v1alpha1.ScreenStopped
		}
		out.Targets = append(out.Targets, v1alpha1.ScreenTarget{Target: t.Kind, State: state, Held: s.held[key]})
	}
	s.mu.Unlock()
	if !found {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	answer(w, http.StatusOK, out)
}

func (s *Server) screenFrames(w http.ResponseWriter, r *http.Request) {
	key, _, ok := s.screenTarget(w, r)
	if !ok || !s.screenAllowed(w, r.PathValue("name")) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "internal", "the response does not stream")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	ticker := time.NewTicker(frameEvery)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		running := s.held[key]
		s.mu.Unlock()
		if running {
			data, _ := json.Marshal(v1alpha1.ScreenFrame{PNG: referenceFrame})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		} else {
			_, _ = fmt.Fprint(w, ": waiting\n\n")
		}
		flusher.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) screenHold(hold bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, held, ok := s.screenTarget(w, r)
		if !ok || hold && !s.screenAllowed(w, r.PathValue("name")) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case hold && held:
			fail(w, http.StatusConflict, v1alpha1.ErrScreenHeld, "the target is taken over already")
		case !hold && !held:
			fail(w, http.StatusConflict, v1alpha1.ErrScreenNotHeld, "the target is not taken over")
		default:
			s.held[key] = hold
			if !hold {
				delete(s.held, key)
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func (s *Server) screenInput(w http.ResponseWriter, r *http.Request) {
	_, held, ok := s.screenTarget(w, r)
	if !ok || !s.screenAllowed(w, r.PathValue("name")) {
		return
	}
	if !held {
		fail(w, http.StatusConflict, v1alpha1.ErrScreenNotHeld, "the target is not taken over")
		return
	}
	var in v1alpha1.ScreenInput
	if err := decode(r, &in); err != nil {
		failWith(w, err)
		return
	}
	switch in.Type {
	case v1alpha1.ScreenClick, v1alpha1.ScreenText, v1alpha1.ScreenScroll:
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "an input is a click, text or a scroll")
	}
}

func (s *Server) screenClear(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.screenTarget(w, r); !ok || !s.screenAllowed(w, r.PathValue("name")) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activityLocked(r.PathValue("name")).Current != nil {
		fail(w, http.StatusConflict, v1alpha1.ErrBotBusy, "the Bot holds a task")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// screenConfirm takes the owner's confirmation of the Bot's task (SCREEN-10): a Bot that declares a target
// is confirmed, and no other.
func (s *Server) screenConfirm(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	targets, found := s.screenTargetsLocked(r.PathValue("name"))
	s.mu.Unlock()
	if !found || len(targets) == 0 {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the Bot declares no screen target")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
