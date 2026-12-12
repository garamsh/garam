package document

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

// compactAfter is how many updates a document's state gathers before
// the hub folds them into it.
const compactAfter = 200

// room is a document's Yjs state held open: while an editor has it
// joined, and for the length of one change through the hub otherwise.
type room struct {
	content  Content
	revision int64
	updates  int
	latest   int
	pending  string
}

// session is one editor joined to a document.
type session struct {
	participant string
	document    string
	joined      time.Time
}

// open answers the document's room, loading it where none is held or
// another process has written since the held one was loaded. The caller
// holds mu.
func (s *service) open(ctx context.Context, id string) (*room, error) {
	head, err := s.repository.Head(ctx, id)
	if err != nil {
		return nil, err
	}
	if r, ok := s.rooms[id]; ok {
		if r.revision == head.Revision {
			return r, nil
		}
		s.drop(id)
	}
	live, err := s.repository.Live(ctx, id)
	if err != nil {
		return nil, err
	}
	content, err := s.engine.Open(live.State)
	if err != nil {
		return nil, errorx.Wrap(err, "open the document's state", errorx.KindInternal)
	}
	r := &room{
		content: content, revision: live.Revision, updates: len(live.Updates),
		latest: live.Latest, pending: live.Pending,
	}
	for _, u := range live.Updates {
		if err := content.Apply(u); err != nil {
			content.Close()
			return nil, errorx.Wrap(err, "read the document's state", errorx.KindInternal)
		}
	}
	if len(live.State) == 0 {
		if err := s.seed(ctx, id, r); err != nil {
			content.Close()
			return nil, err
		}
	}
	s.rooms[id] = r
	return r, nil
}

// seed makes the Yjs state of a document kept before its content was
// one from its latest version's content.
func (s *service) seed(ctx context.Context, id string, r *room) error {
	latest, err := s.repository.Version(ctx, id, r.latest)
	if err != nil {
		return err
	}
	if _, err := r.content.Edit(deltaOf("", latest.Content)); err != nil {
		return errorx.Wrap(err, "make the document's state", errorx.KindInternal)
	}
	state, err := r.content.State()
	if err != nil {
		return errorx.Wrap(err, "make the document's state", errorx.KindInternal)
	}
	r.revision, err = s.repository.Compact(ctx, id, r.revision, state)
	r.updates = 0
	return err
}

// drop closes the document's room. The caller holds mu.
func (s *service) drop(id string) {
	if r, ok := s.rooms[id]; ok {
		r.content.Close()
		delete(s.rooms, id)
	}
}

// release closes the document's room unless an editor has it joined.
// The caller holds mu.
func (s *service) release(id string) {
	for _, se := range s.sessions {
		if se.document == id {
			return
		}
	}
	s.drop(id)
}

// inRoom runs step on the document's room, and once more on a room
// loaded again where another process wrote between, since step's write
// is then refused as stale. The caller holds mu.
func (s *service) inRoom(ctx context.Context, id string, step func(*room) error) error {
	for attempt := 0; ; attempt++ {
		r, err := s.open(ctx, id)
		if err != nil {
			return err
		}
		err = step(r)
		if !errors.Is(err, ErrStale) || attempt > 0 {
			if err != nil {
				// The room may hold a change its write did not keep.
				s.drop(id)
			}
			return err
		}
		s.drop(id)
	}
}

// settle records the room's live edits as a version. The caller holds
// mu.
func (s *service) settle(ctx context.Context, id string, r *room) error {
	if r.pending == "" {
		return nil
	}
	text, err := r.content.Text()
	if err != nil {
		return errorx.Wrap(err, "read the document's content", errorx.KindInternal)
	}
	latest, err := s.repository.Version(ctx, id, r.latest)
	if err != nil {
		return err
	}
	w := Write{Document: id, Revision: r.revision, Settle: true}
	if text != latest.Content {
		next := latest.next(KindEdit, r.pending)
		next.Number, next.At, next.Content = latest.Number+1, s.now().UTC(), text
		w = Write{Document: id, Revision: r.revision, Version: &next}
	}
	revision, err := s.repository.Write(ctx, w)
	if err != nil {
		return err
	}
	r.revision, r.pending = revision, ""
	if w.Version != nil {
		r.latest = w.Version.Number
		s.emit(Event{Kind: EventChanged, Document: id})
	}
	return nil
}

func (s *service) Join(ctx context.Context, participant, id string) (Session, error) {
	if _, err := s.writer(ctx, participant); err != nil {
		return Session{}, err
	}
	level, err := s.Access(ctx, participant, id)
	if err != nil {
		return Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.open(ctx, id)
	if err != nil {
		return Session{}, err
	}
	state, err := r.content.State()
	if err != nil {
		s.release(id)
		return Session{}, errorx.Wrap(err, "read the document's state", errorx.KindInternal)
	}
	joined := Session{ID: rand.Text(), Document: id, State: state, Version: r.latest, Level: level}
	s.sessions[joined.ID] = session{participant: participant, document: id, joined: s.now().UTC()}
	s.emit(Event{Kind: EventChanged, Document: id})
	return joined, nil
}

func (s *service) Push(ctx context.Context, sessionID string, update []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.sessions[sessionID]
	if !ok {
		return ErrUnknownSession
	}
	level, err := s.Access(ctx, se.participant, se.document)
	if err != nil {
		return err
	}
	if level != LevelEdit {
		return ErrSuggestOnly
	}
	err = s.inRoom(ctx, se.document, func(r *room) error {
		if r.pending != "" && r.pending != se.participant {
			if err := s.settle(ctx, se.document, r); err != nil {
				return err
			}
		}
		if err := r.content.Apply(update); err != nil {
			return errorx.Wrap(ErrResync, err.Error())
		}
		text, err := r.content.Text()
		if err != nil {
			return errorx.Wrap(err, "read the document's content", errorx.KindInternal)
		}
		if err := validContent(text); err != nil {
			return errorx.Wrap(ErrResync, err.Error())
		}
		latest, err := s.repository.Version(ctx, se.document, r.latest)
		if err != nil {
			return err
		}
		if err := validFormat(latest.Format, text); err != nil {
			return errorx.Wrap(ErrResync, err.Error())
		}
		revision, err := s.repository.Write(ctx, Write{
			Document: se.document, Revision: r.revision, Update: update, Pending: se.participant,
		})
		if err != nil {
			return err
		}
		r.revision, r.pending, r.updates = revision, se.participant, r.updates+1
		if r.updates > compactAfter {
			return s.compact(ctx, se.document, r)
		}
		return nil
	})
	if errors.Is(err, ErrResync) {
		delete(s.sessions, sessionID)
		s.release(se.document)
		s.emit(Event{Kind: EventChanged, Document: se.document})
		return err
	}
	if err != nil {
		return err
	}
	s.emit(Event{Kind: EventUpdate, Document: se.document, Update: update, Session: sessionID})
	return nil
}

// compact folds the room's updates into its state. The caller holds mu.
func (s *service) compact(ctx context.Context, id string, r *room) error {
	state, err := r.content.State()
	if err != nil {
		return errorx.Wrap(err, "read the document's state", errorx.KindInternal)
	}
	revision, err := s.repository.Compact(ctx, id, r.revision, state)
	if err != nil {
		return err
	}
	r.revision, r.updates = revision, 0
	return nil
}

func (s *service) Checkpoint(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkpoint(ctx, id)
}

// checkpoint records the document's live edits as a version. The
// caller holds mu.
func (s *service) checkpoint(ctx context.Context, id string) error {
	head, err := s.repository.Head(ctx, id)
	if err != nil || head.Pending == "" {
		return err
	}
	err = s.inRoom(ctx, id, func(r *room) error { return s.settle(ctx, id, r) })
	s.release(id)
	return err
}

func (s *service) Leave(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	se, ok := s.sessions[sessionID]
	if !ok {
		return ErrUnknownSession
	}
	delete(s.sessions, sessionID)
	s.emit(Event{Kind: EventChanged, Document: se.document})
	return s.checkpoint(ctx, se.document)
}

func (s *service) Editors(ctx context.Context, id string) ([]Editor, error) {
	if _, err := s.repository.Head(ctx, id); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.editorsOf(id, s.now(), s.joinedByDocument()[id]), nil
}

func (s *service) Editing(context.Context) ([]Editing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	joined := s.joinedByDocument()
	ids := map[string]bool{}
	for id := range joined {
		ids[id] = true
	}
	for id := range s.wrote {
		ids[id] = true
	}
	editing := []Editing{}
	for id := range ids {
		if editors := s.editorsOf(id, now, joined[id]); len(editors) > 0 {
			editing = append(editing, Editing{Document: id, Editors: editors})
		}
	}
	slices.SortFunc(editing, func(a, b Editing) int { return cmp.Compare(a.Document, b.Document) })
	return editing, nil
}

// joinedByDocument indexes the open sessions once: for each document, the
// time each participant joined it first. The caller holds mu.
func (s *service) joinedByDocument() map[string]map[string]time.Time {
	joined := map[string]map[string]time.Time{}
	for _, se := range s.sessions {
		if joined[se.document] == nil {
			joined[se.document] = map[string]time.Time{}
		}
		if at, ok := joined[se.document][se.participant]; !ok || se.joined.Before(at) {
			joined[se.document][se.participant] = se.joined
		}
	}
	return joined
}

// editorsOf answers who is editing the document id at now, the earliest
// first, given when each participant with a session on it joined. The
// caller holds mu.
func (s *service) editorsOf(id string, now time.Time, joined map[string]time.Time) []Editor {
	since := maps.Clone(joined)
	if since == nil {
		since = map[string]time.Time{}
	}
	for participant, at := range s.wrote[id] {
		if now.Sub(at) > EditingWindow {
			continue
		}
		if _, ok := since[participant]; !ok {
			since[participant] = at
		}
	}
	editors := []Editor{}
	for participant, at := range since {
		editors = append(editors, Editor{Participant: participant, Since: at})
	}
	slices.SortFunc(editors, func(a, b Editor) int {
		return cmp.Or(a.Since.Compare(b.Since), cmp.Compare(a.Participant, b.Participant))
	})
	return editors
}

func (s *service) Watch(see func(Event)) (stop func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watched++
	key := s.watched
	s.watchers[key] = see
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, key)
	}
}

// emit tells the watchers of e. The caller holds mu.
func (s *service) emit(e Event) {
	for _, see := range s.watchers {
		see(e)
	}
}
