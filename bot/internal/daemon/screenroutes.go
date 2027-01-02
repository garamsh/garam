package daemon

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/screen"
)

var (
	// ErrScreenForbidden is a peer that is admitted but is not the place owner (SCREEN-2).
	ErrScreenForbidden = errors.New("the screen is the place owner's")
	// ErrScreenHeld is a target the owner took over already (SCREEN-4).
	ErrScreenHeld = errors.New("the screen target is taken over already")
	// ErrScreenNotHeld is a target the owner has not taken over (SCREEN-4, SCREEN-5).
	ErrScreenNotHeld = errors.New("the screen target is not taken over")
	// ErrScreenStopped is a target the place's decision refuses, which is as stopped for the owner as for the Bot (SCREEN-11).
	ErrScreenStopped = errors.New("the screen target is stopped")
	// ErrBotBusy is a Bot that holds a task, whose profile is not emptied (SCREEN-7).
	ErrBotBusy = errors.New("the Bot holds a task")
)

// frameEvery is how often a frame of a watched target is sent (SCREEN-3).
const frameEvery = time.Second

// WithScreens serves the Bots' screens to their owner through hub (SCREEN-1 to SCREEN-9). Without it no
// Bot has a target the owner sees.
func WithScreens(hub *ScreenHub) HandlerOption { return func(h *handler) { h.screens = hub } }

// screenOwner serves a screen route to the uids that name the place owner alone (SCREEN-2).
func (h *handler) screenOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			h.fail(w, r, ErrScreenForbidden)
			return
		}
		next(w, r)
	}
}

// screenOf is the manager of the Bot the route names, which the place holds.
func (h *handler) screenOf(r *http.Request) (*screen.Manager, error) {
	name := r.PathValue("name")
	if _, err := h.svc.Object(v1alpha1.KindBot, name); err != nil {
		return nil, err
	}
	if h.screens == nil {
		return nil, fmt.Errorf("%w: the Bot declares no screen target the daemon runs", ErrNotFound)
	}
	bot, ok, err := h.svc.AccessBot(name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: the Bot declares no screen target the daemon runs", ErrNotFound)
	}
	of, uid := screenHome(name, bot)
	return h.screens.manager(h.svc, of, uid), nil
}

// screenErr is err as the refusal the route answers.
func screenErr(err error) error {
	switch {
	case errors.Is(err, screen.ErrNoTarget):
		return fmt.Errorf("%w: the Bot has no such screen target on", ErrNotFound)
	case errors.Is(err, screen.ErrHeld):
		return ErrScreenHeld
	case errors.Is(err, screen.ErrNotHeld), errors.Is(err, screen.ErrNotRunning):
		return ErrScreenNotHeld
	case errors.Is(err, screen.ErrStopped):
		return ErrScreenStopped
	}
	return err
}

func (h *handler) listScreen(w http.ResponseWriter, r *http.Request) {
	out := v1alpha1.ScreenTargets{Targets: []v1alpha1.ScreenTarget{}}
	m, err := h.screenOf(r)
	switch {
	case errors.Is(err, ErrNotFound) && h.botHeld(r):
		answer(w, http.StatusOK, out)
		return
	case err != nil:
		h.fail(w, r, err)
		return
	}
	for _, s := range m.States(r.Context()) {
		out.Targets = append(out.Targets, v1alpha1.ScreenTarget{Target: s.Target, State: s.State, Held: s.Held})
	}
	answer(w, http.StatusOK, out)
}

// botHeld reports whether the place holds the route's Bot.
func (h *handler) botHeld(r *http.Request) bool {
	_, err := h.svc.Object(v1alpha1.KindBot, r.PathValue("name"))
	return err == nil
}

func (h *handler) holdScreen(hold bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := h.screenOf(r)
		if err == nil {
			if hold {
				err = m.Hold(r.Context(), r.PathValue("target"))
			} else {
				err = m.Release(r.Context(), r.PathValue("target"))
			}
		}
		if err != nil {
			h.fail(w, r, screenErr(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) inputScreen(w http.ResponseWriter, r *http.Request) {
	m, err := h.screenOf(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	target := r.PathValue("target")
	for _, s := range m.States(r.Context()) {
		switch {
		case s.Target == target && s.State == v1alpha1.ScreenStopped:
			h.fail(w, r, ErrScreenStopped)
			return
		case s.Target == target && !s.Held:
			h.fail(w, r, ErrScreenNotHeld)
			return
		}
	}
	var in v1alpha1.ScreenInput
	if err := decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	switch in.Type {
	case v1alpha1.ScreenClick, v1alpha1.ScreenText, v1alpha1.ScreenScroll:
	default:
		h.fail(w, r, fmt.Errorf("%w: an input is a click, text or a scroll, not %q", ErrInvalidRequest, in.Type))
		return
	}
	if err := m.Do(r.Context(), target, screen.Input{Type: in.Type, X: in.X, Y: in.Y, Text: in.Text, DX: in.DX, DY: in.DY}); err != nil {
		h.fail(w, r, screenErr(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) clearScreen(w http.ResponseWriter, r *http.Request) {
	m, err := h.screenOf(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// The Manager makes the check as it empties the profile, under its lock, so that no call of the Bot
	// starts a browser between the two.
	err = m.Clear(r.Context(), r.PathValue("target"), func() error { return h.screenIdle(r.PathValue("name")) })
	if err != nil {
		h.fail(w, r, screenErr(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// screenIdle is ErrBotBusy where a Bot that works the screen of the Bot name holds a task: that one, the Bot it
// is a chat of, or another chat of theirs.
func (h *handler) screenIdle(name string) error {
	bot, _, err := h.svc.AccessBot(name)
	if err != nil {
		return err
	}
	of, uid := screenHome(name, bot)
	sharers := []string{of}
	for side := range h.svc.WorkingFor(of) {
		if b, ok, err := h.svc.AccessBot(side); err != nil {
			return err
		} else if ok && b.Shares != nil && b.Shares.UID == uid {
			sharers = append(sharers, side)
		}
	}
	for _, sharer := range sharers {
		activity, err := h.svc.Activity(sharer)
		if err != nil {
			return err
		}
		if activity.Current != nil {
			return ErrBotBusy
		}
	}

	return nil
}

// confirmScreen is the owner's confirmation that the Bot may use the screen for the task it has in hand,
// or for its next one where it has none (SCREEN-10). It is no change of the declaration.
func (h *handler) confirmScreen(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := h.screenOf(r); err != nil {
		h.fail(w, r, err)
		return
	}
	bot, ok, err := h.svc.AccessBot(name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok || len(bot.ScreenTargets) == 0 {
		h.fail(w, r, fmt.Errorf("%w: the Bot declares no screen target the daemon runs", ErrNotFound))
		return
	}
	h.screens.confirm(h.svc, name, bot)
	w.WriteHeader(http.StatusNoContent)
}

// framesScreen streams the target's frames until the client leaves or the target is no longer declared
// on (SCREEN-3). A frame is written to this response alone.
func (h *handler) framesScreen(w http.ResponseWriter, r *http.Request) {
	m, err := h.screenOf(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	target := r.PathValue("target")
	if _, err := m.Frame(r.Context(), target); errors.Is(err, screen.ErrNoTarget) || errors.Is(err, screen.ErrStopped) {
		h.fail(w, r, screenErr(err))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.fail(w, r, errors.New("the response does not stream"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	ticker := time.NewTicker(frameEvery)
	defer ticker.Stop()
	for {
		png, err := m.Frame(r.Context(), target)
		switch {
		case err == nil:
			data, _ := json.Marshal(v1alpha1.ScreenFrame{PNG: base64.StdEncoding.EncodeToString(png)})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		case errors.Is(err, screen.ErrNoTarget), errors.Is(err, screen.ErrStopped):
			return
		default:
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
