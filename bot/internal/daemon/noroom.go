package daemon

import (
	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
)

// SetNoRoom ends what each Bot does as a stop does, and assigns none of them again until the room is back.
func (s *service) SetNoRoom(held bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noRoom == held {
		return
	}
	s.noRoom = held
	for _, o := range s.objects {
		if _, ok := o.value.(*declaration.Bot); !ok {
			continue
		}
		delete(s.reports, o.name)
		if held {
			if a := s.activity[o.name]; a != nil && a.cancel(s.clock()) {
				s.changed(v1alpha1.ChangeObject, o.key())
			}
			s.endBegunStepsLocked(o.name)
		}
		s.writeStatus(o)
	}
}
