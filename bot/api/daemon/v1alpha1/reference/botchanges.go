package reference

import (
	"net/http"
	"slices"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// recordPutLocked records what putting o in the place of old, nil where it is made, changes (CHG-2). The
// fixture runs no Bot, so no line names one. s.mu is held.
func (s *Server) recordPutLocked(r *http.Request, old, o *object) {
	change := v1alpha1.BotChange{Bot: o.name, Change: v1alpha1.BotChangeCreated, Owner: o.owner}
	if old != nil {
		was, okWas := old.value.(*declaration.Bot)
		is, okIs := o.value.(*declaration.Bot)
		if !okWas || !okIs {
			return
		}
		change.Change, change.Fields = v1alpha1.BotChangeChanged, v1alpha1.ChangedFields(was, is, old.form, o.form)
		if len(change.Fields) == 0 {
			return
		}
	}
	s.recordLocked(r, change)
}

// recordLocked adds change, which r asked for, to the record (CHG-4). s.mu is held.
func (s *Server) recordLocked(r *http.Request, change v1alpha1.BotChange) {
	if uid, ok := v1alpha1.Peer(r.Context()); ok {
		change.UID = &uid
	}
	change.At, change.Count = s.opts.Now().UTC(), 1
	if change.Change == v1alpha1.BotChangeDeleted {
		s.botChanges = slices.DeleteFunc(s.botChanges, func(l v1alpha1.BotChange) bool { return l.Bot == change.Bot })
	}
	if i := slices.IndexFunc(s.botChanges, func(l v1alpha1.BotChange) bool {
		return change.Change == v1alpha1.BotChangeChanged && l.Change == change.Change && l.Bot == change.Bot && l.Owner == change.Owner &&
			l.UID != nil && change.UID != nil && *l.UID == *change.UID && slices.Equal(l.Fields, change.Fields) && change.At.Sub(l.At) < 10*time.Minute
	}); i >= 0 {
		joined := s.botChanges[i]
		change.Count, change.Since = joined.Count+1, joined.Since
		if change.Since == nil {
			change.Since = &joined.At
		}
		s.botChanges = slices.Delete(s.botChanges, i, i+1)
	}
	s.botChanges = append(s.botChanges, change)
}

// listBotChanges answers one Bot's lines, the newest first (CHG-1).
func (s *Server) listBotChanges(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("bot")
	if name == "" {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "bot names the Bot")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := []v1alpha1.BotChange{}
	for _, line := range slices.Backward(s.botChanges) {
		if line.Bot == name {
			found = append(found, line)
		}
	}
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.BotChange]{Items: found})
}
