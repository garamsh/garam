package reference

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// messageID is the identifier a message takes (MSG-1).
var messageID = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

// FinishMessage ends the task of a Bot's waiting message with outcome and result, as the Bot's host does.
func (s *Server) FinishMessage(bot, id, outcome, result string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.messages[bot][id]
	if m == nil || m.State != v1alpha1.MessageWaiting {
		return fmt.Errorf("%s has no waiting message %q", bot, id)
	}
	done := s.opts.Now().UTC().Truncate(time.Second)
	m.State, m.Outcome, m.Result, m.DoneAt = v1alpha1.MessageDone, outcome, result, &done
	if s.stopping[bot] && s.awaited[bot] == id && s.activityLocked(bot).Current == nil {
		s.completeStopLocked(bot)
	}
	return nil
}

// MessageFiles are the files the Bot was given with the message id, as a test reads what the server
// kept: the reference runs no host, so nothing else takes them.
func (s *Server) MessageFiles(bot, id string) []v1alpha1.MessageFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.files[bot][id])
}

func (s *Server) putMessage(w http.ResponseWriter, r *http.Request) {
	bot, id := r.PathValue("name"), r.PathValue("id")
	data, err := io.ReadAll(r.Body)
	if err != nil {
		failWith(w, err)
		return
	}
	given, err := v1alpha1.DecodeNewMessage(data)
	if err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
		return
	}
	switch {
	case !messageID.MatchString(id):
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "not a message identifier")
		return
	case given.Content == "" || len(given.Content) > v1alpha1.MaxBody:
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "content is empty or too long")
		return
	}
	// What a refusal says names a variable at most, never a value (MSG-9).
	if err := agent.CheckEnvironment(given.Environment); err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
		return
	}
	// What a refusal says names a file's position at most, never its name or content (MSG-10).
	if err := v1alpha1.CheckFiles(given.Files); err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
		return
	}
	// The reference runs no engine, so it continues no conversation and keeps none of it (MSG-16).
	if err := agent.CheckTurn(given.Conversation, given.Earlier); err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, err.Error())
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+bot]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	if _, held := s.messages[bot][id]; held {
		fail(w, http.StatusConflict, v1alpha1.ErrMessageHeld, "the Bot was given a message under that identifier")
		return
	}
	m := &v1alpha1.Message{ID: id, State: v1alpha1.MessageWaiting, GivenAt: s.opts.Now().UTC().Truncate(time.Second)}
	if s.messages[bot] == nil {
		s.messages[bot] = map[string]*v1alpha1.Message{}
	}
	s.messages[bot][id] = m
	if len(given.Files) > 0 {
		if s.files[bot] == nil {
			s.files[bot] = map[string][]v1alpha1.MessageFile{}
		}
		s.files[bot][id] = given.Files
	}
	// The reference runs no host, so the variables are held for none: nothing keeps them (MSG-9).
	answer(w, http.StatusCreated, m)
}

// messageLocked is the message the request names, answering 404 where there is none. s.mu is held.
func (s *Server) messageLocked(w http.ResponseWriter, r *http.Request) (*v1alpha1.Message, bool) {
	m := s.messages[r.PathValue("name")][r.PathValue("id")]
	if m == nil {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such message")
	}
	return m, m != nil
}

func (s *Server) getMessage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.messageLocked(w, r); ok {
		answer(w, http.StatusOK, m)
	}
}

func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.messageLocked(w, r)
	if !ok {
		return
	}
	if m.State == v1alpha1.MessageWaiting {
		fail(w, http.StatusConflict, v1alpha1.ErrMessageNotDone, "the message's task has not ended")
		return
	}
	// The identifier stays, with no message under it: it is never given again (MSG-7).
	s.messages[r.PathValue("name")][m.ID] = nil
	s.forgetStepsLocked(r.PathValue("name"), m.ID)
	delete(s.files[r.PathValue("name")], m.ID)
	w.WriteHeader(http.StatusNoContent)
}

// forgetMessages ends and drops messages (MSG-13). The reference runs no engine, so no record of a
// task is anywhere else, and no task of one runs.
func (s *Server) forgetMessages(w http.ResponseWriter, r *http.Request) {
	var request v1alpha1.ForgetMessages
	if err := decode(r, &request); err != nil || len(request.IDs) == 0 || len(request.IDs) > v1alpha1.MaxForgotten {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "ids takes 1 to 1000 message identifiers")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bot := r.PathValue("name")
	if _, ok := s.objects[v1alpha1.KindBot+"/"+bot]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	for _, id := range request.IDs {
		if _, held := s.messages[bot][id]; held {
			s.messages[bot][id] = nil
			s.forgetStepsLocked(bot, id)
			delete(s.files[bot], id)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
