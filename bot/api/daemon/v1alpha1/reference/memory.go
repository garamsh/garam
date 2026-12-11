package reference

import (
	"errors"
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

// SetMemory gives a Bot a home, if it has none, in which the memory file holds content: the fixture's
// stand-in for the Bot having written it (MEM-1, MEM-2).
func (s *Server) SetMemory(bot, file, content string, fifo bool) error {
	if file != v1alpha1.MemoryIndex && !topicFile.MatchString(file) {
		return fmt.Errorf("%q is neither MEMORY.md nor a file of memory/", file)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.homes[bot] == nil {
		s.homes[bot] = map[string]string{}
	}
	s.homes[bot][file] = content
	// A FIFO is a file the daemon does not read, whatever size it is sized at (MEM-3).
	if fifo {
		s.fifos[bot+"/"+file] = true
	}

	return nil
}

// home is the Bot's memory files, or answers that the Bot is not held or has no home (MEM-1). The
// caller holds s.mu and releases it before it answers.
func (s *Server) home(bot string) (map[string]string, error) {
	if _, ok := s.objects[v1alpha1.KindBot+"/"+bot]; !ok {
		return nil, &refusal{http.StatusNotFound, v1alpha1.ErrNotFound, "no such Bot"}
	}
	files, ok := s.homes[bot]
	if !ok {
		return nil, &refusal{http.StatusNotFound, v1alpha1.ErrNoHome, "the Bot has no home the reference reads"}
	}

	return files, nil
}

// refusal is an answer that is an error.
type refusal struct {
	status     int
	code, text string
}

func (r *refusal) Error() string { return r.code + ": " + r.text }

func failMemory(w http.ResponseWriter, err error) {
	var r *refusal
	if errors.As(err, &r) {
		fail(w, r.status, r.code, r.text)
		return
	}
	fail(w, http.StatusInternalServerError, "internal", err.Error())
}

func (s *Server) getMemory(w http.ResponseWriter, r *http.Request) {
	file := v1alpha1.MemoryIndex
	if topic := r.PathValue("topic"); topic != "" {
		if !topicFile.MatchString(topic) || strings.Contains(topic, "..") {
			fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "not a file of memory/")
			return
		}
		file = topic
	}
	s.mu.Lock()
	files, err := s.home(r.PathValue("name"))
	content, found, fifo := "", false, false
	if err == nil {
		content, found = files[file]
		fifo = s.fifos[r.PathValue("name")+"/"+file]
	}
	s.mu.Unlock()
	switch {
	case err != nil:
		failMemory(w, err)
	case fifo:
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the memory file is not a regular file")
	case len(content) > v1alpha1.MaxMemoryFile:
		fail(w, http.StatusRequestEntityTooLarge, v1alpha1.ErrMemoryTooLarge, "the memory file is past 1 MiB")
	case !found && file != v1alpha1.MemoryIndex:
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the Bot holds no such memory file")
	default:
		answer(w, http.StatusOK, v1alpha1.MemoryFile{File: file, Content: content})
	}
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
		s.mu.Lock()
		err := s.change(r.PathValue("name"), edit)
		s.mu.Unlock()
		if err != nil {
			failMemory(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// change replaces or drops the line of a memory file (MEM-5, MEM-6). The caller holds s.mu.
func (s *Server) change(bot string, edit v1alpha1.MemoryEdit) error {
	files, err := s.home(bot)
	if err != nil {
		return err
	}
	content, found := files[edit.File]
	switch {
	case !found:
		return &refusal{http.StatusNotFound, v1alpha1.ErrNotFound, "the Bot holds no such memory file"}
	case s.fifos[bot+"/"+edit.File]:
		return &refusal{http.StatusNotFound, v1alpha1.ErrNotFound, "the memory file is not a regular file"}
	case len(content) > v1alpha1.MaxMemoryFile:
		return &refusal{http.StatusRequestEntityTooLarge, v1alpha1.ErrMemoryTooLarge, "the memory file is past 1 MiB"}
	}
	lines := strings.SplitAfter(content, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if edit.Line > len(lines) || strings.TrimRight(lines[edit.Line-1], "\r\n") != edit.Was {
		return &refusal{http.StatusConflict, v1alpha1.ErrMemoryChanged, "the line is not what the client read"}
	}
	if edit.Text == "" {
		lines = append(lines[:edit.Line-1], lines[edit.Line:]...)
	} else {
		old := lines[edit.Line-1]
		ending := old[len(strings.TrimRight(old, "\r\n")):]
		if ending == "" {
			ending = "\n"
		}
		lines[edit.Line-1] = edit.Text + ending
	}
	result := strings.Join(lines, "")
	if edit.Text != "" && len(result) > v1alpha1.MaxMemoryFile {
		return &refusal{http.StatusRequestEntityTooLarge, v1alpha1.ErrMemoryTooLarge, "the change would leave the file past 1 MiB"}
	}
	files[edit.File] = result

	return nil
}
