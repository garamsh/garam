package reference

import (
	"encoding/json"
	"net/http"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// The reference daemon makes no workspace on a PC, so it keeps no folder: what is left to serve of
// DIR-1 to DIR-8 is who is answered and what is refused.

func ownerFolders(owners []int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			fail(w, http.StatusForbidden, v1alpha1.ErrFoldersForbidden, "the Bots' folders are the place owner's")
			return
		}
		h(w, r)
	}
}

func (s *Server) botFolders(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+r.PathValue("name")]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	answer(w, http.StatusOK, v1alpha1.BotFolderList{Folders: []v1alpha1.BotFolder{}})
}

func (s *Server) checkBotFolders(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+r.PathValue("name")]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) leftFolderSize(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.LeftFolderSize{})
}

func (s *Server) removeBotFolders(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[v1alpha1.KindBot+"/"+name]; !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	if !s.stopped[name] {
		fail(w, http.StatusConflict, v1alpha1.ErrBotBusy, "the Bot has not stopped")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) leftFolders(w http.ResponseWriter, _ *http.Request) {
	answer(w, http.StatusOK, v1alpha1.LeftFolderList{Items: []v1alpha1.LeftFolder{}})
}

func (s *Server) removeLeftFolders(w http.ResponseWriter, r *http.Request) {
	var removal v1alpha1.LeftFolderRemoval
	if err := json.NewDecoder(r.Body).Decode(&removal); err != nil || removal.UID == "" {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "uid names whose folders go")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
