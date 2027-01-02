package daemon

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// toolOwner serves next to the place owner's uids alone: the calls carry a Bot's work and an answer
// acts as its tool server, so any other admitted peer, a controller's connector included, is refused
// (TOOLS-5).
func (h *handler) toolOwner(owners []int, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			answer(w, http.StatusForbidden, v1alpha1.Error{Error: v1alpha1.ErrToolForbidden, Message: "the tools are the place owner's"})
			return
		}
		next(w, r)
	}
}

// putToolList gives a Bot's controller-mode entry its list (TOOLS-1).
func (h *handler) putToolList(w http.ResponseWriter, r *http.Request) {
	var list v1alpha1.ToolList
	if err := decode(r, &list); err != nil {
		h.fail(w, r, err)
		return
	}
	held, err := h.svc.PutToolList(r.PathValue("name"), r.PathValue("tool"), list)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, held)
}

// getToolList answers one list (TOOLS-3).
func (h *handler) getToolList(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ToolList(r.PathValue("name"), r.PathValue("tool"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, list)
}

// deleteToolList drops one list (TOOLS-3).
func (h *handler) deleteToolList(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteToolList(r.PathValue("name"), r.PathValue("tool")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// takeToolCalls answers the calls no poll has taken, holding the request up to wait seconds for one
// (CALL-3).
func (h *handler) takeToolCalls(w http.ResponseWriter, r *http.Request) {
	wait := v1alpha1.MaxToolCallsWait
	if raw := r.URL.Query().Get("wait"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > v1alpha1.MaxToolCallsWait {
			h.fail(w, r, wrapInvalid("wait is from 0 to 50"))
			return
		}
		wait = n
	}
	calls := h.svc.TakeToolCalls(r.Context(), time.Duration(wait)*time.Second)
	if r.Context().Err() != nil {
		// The client went before it was answered, so the calls are the next poll's (CALL-4).
		h.svc.ReturnToolCalls(calls)
		return
	}
	if h.turns != nil {
		for i := range calls {
			calls[i].GitHubReached = h.turns.Reached(h.svc, calls[i].Bot, calls[i].Task)
		}
	}
	answer(w, http.StatusOK, v1alpha1.ToolCalls{Calls: calls})
}

// handOverTools takes a client's word that another program serves the tools next (CALL-11).
func (h *handler) handOverTools(w http.ResponseWriter, _ *http.Request) {
	h.svc.HandOverTools()
	w.WriteHeader(http.StatusNoContent)
}

// answerToolCall takes the client's answer to a call it was given (CALL-5). The answer is never
// logged (DMN-9).
func (h *handler) answerToolCall(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	given, err := v1alpha1.ReadToolAnswer(data)
	if err != nil {
		h.fail(w, r, wrapInvalid(err.Error()))
		return
	}
	if err := h.svc.AnswerToolCall(r.PathValue("id"), given); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// wrapInvalid is a refusal of the request as invalid, for why.
func wrapInvalid(why string) error { return fmt.Errorf("%w: %s", ErrInvalidRequest, why) }
