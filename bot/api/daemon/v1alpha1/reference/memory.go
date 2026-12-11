package reference

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// topicFile is a file of memory/ (MEM-2).
var topicFile = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*\.md$`)

// ownerMemory serves h to the uids the place names as its owner's alone (MEM-4).
func ownerMemory(owners []int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !v1alpha1.Admitted(r.Context(), owners) {
			fail(w, http.StatusForbidden, v1alpha1.ErrMemoryForbidden, "the memory is the place owner's")
			return
		}
		h(w, r)
	}
}

// noHome answers as a daemon that links no workspace provider does: a Bot it holds has no home to
// read, so the reference serves no memory of its own (MEM-1).
func (s *Server) noHome(w http.ResponseWriter, bot string) {
	s.mu.Lock()
	_, ok := s.objects[v1alpha1.KindBot+"/"+bot]
	s.mu.Unlock()
	if !ok {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot")
		return
	}
	fail(w, http.StatusNotFound, v1alpha1.ErrNoHome, "the reference daemon gives a Bot no home")
}

func (s *Server) getMemory(w http.ResponseWriter, r *http.Request) {
	if topic := r.PathValue("topic"); topic != "" && (!topicFile.MatchString(topic) || strings.Contains(topic, "..")) {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "not a file of memory/")
		return
	}
	s.noHome(w, r.PathValue("name"))
}

func (s *Server) changeMemory(replace bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var edit v1alpha1.MemoryEdit
		if err := decode(r, &edit); err != nil {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the body is not a memory edit")
			return
		}
		switch {
		case edit.File != v1alpha1.MemoryIndex && !topicFile.MatchString(edit.File),
			edit.Line < 1, edit.Was == "", strings.ContainsAny(edit.Was+edit.Text, "\r\n"),
			len(edit.Text) > v1alpha1.MaxMemoryLine, replace != (edit.Text != ""):
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, fmt.Sprintf("not a valid %s of a memory line", map[bool]string{true: "edit", false: "forget"}[replace]))
			return
		}
		s.noHome(w, r.PathValue("name"))
	}
}
