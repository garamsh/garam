package document

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Create(ctx context.Context, author string, d Draft) (Document, error) {
	d, err := d.valid()
	if err != nil {
		return Document{}, err
	}
	if _, err := s.writer(ctx, author); err != nil {
		return Document{}, err
	}
	if err := s.folderExists(ctx, d.Folder); err != nil {
		return Document{}, err
	}
	content, err := s.engine.Open(nil)
	if err != nil {
		return Document{}, errorx.Wrap(err, "make the document's state", errorx.KindInternal)
	}
	defer content.Close()
	if _, err := content.Edit(deltaOf("", d.Content)); err != nil {
		return Document{}, errorx.Wrap(err, "make the document's state", errorx.KindInternal)
	}
	state, err := content.State()
	if err != nil {
		return Document{}, errorx.Wrap(err, "make the document's state", errorx.KindInternal)
	}
	now := s.now().UTC()
	doc := Document{
		Summary: Summary{
			ID: cmp.Or(d.Key, rand.Text()), Title: d.Title, Description: d.Description, Format: d.Format, Folder: d.Folder,
			Author: author, Editor: author, Version: 1, CreatedAt: now, ChangedAt: now,
		},
		Content: d.Content,
	}
	first := Version{
		Number: 1, Kind: KindCreate, Author: author, At: now,
		Title: d.Title, Description: d.Description, Format: d.Format, Content: d.Content,
	}
	if err := s.repository.Add(ctx, doc, first, state); err != nil {
		return Document{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wrote[doc.ID] = map[string]time.Time{author: now}
	return doc, nil
}

func (s *service) Change(ctx context.Context, editor, id string, d Draft) (Document, error) {
	d, err := d.valid()
	if err != nil {
		return Document{}, err
	}
	if err := s.mayEdit(ctx, editor, id); err != nil {
		return Document{}, err
	}
	var base string
	if d.Version != 0 {
		v, err := s.repository.Version(ctx, id, d.Version)
		if err != nil {
			return Document{}, err
		}
		base = v.Content
	}
	return s.commit(ctx, id, nil, func(latest Version) (Version, error) {
		next := latest.next(KindEdit, editor)
		next.Title, next.Description, next.Format, next.Content = d.Title, d.Description, d.Format, d.Content
		if d.Version != 0 {
			merged, ok := rebase(base, d.Content, latest.Content)
			if !ok {
				return Version{}, ErrConflict
			}
			next.Content = merged
		}
		return next, nil
	})
}

func (s *service) Remove(ctx context.Context, actor, id string) error {
	if actor != participant.OwnerID {
		return ErrOwnerOnly
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.repository.Remove(ctx, id); err != nil {
		return err
	}
	for key, se := range s.sessions {
		if se.document == id {
			delete(s.sessions, key)
		}
	}
	s.drop(id)
	delete(s.wrote, id)
	s.emit(Event{Kind: EventChanged, Document: id})
	return nil
}

// commit makes a change through the hub: the live edits up to now are
// recorded, then write answers the next version from the latest, which
// is kept, its content sent to the live editors as an update. A
// version that changes nothing is not kept. decision, if any, is
// closed with the change. It answers the document as it then stands.
func (s *service) commit(
	ctx context.Context, id string, decision *Decision, write func(latest Version) (Version, error),
) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.inRoom(ctx, id, func(r *room) error {
		if err := s.settle(ctx, id, r); err != nil {
			return err
		}
		latest, err := s.repository.Version(ctx, id, r.latest)
		if err != nil {
			return err
		}
		next, err := write(latest)
		if err != nil {
			return err
		}
		if err := validContent(next.Content); err != nil {
			return err
		}
		if err := validFormat(next.Format, next.Content); err != nil {
			return err
		}
		w := Write{Document: id, Revision: r.revision, Decision: decision}
		if next.Title != latest.Title || next.Description != latest.Description ||
			next.Format != latest.Format || next.Content != latest.Content {
			next.Number, next.At = latest.Number+1, s.now().UTC()
			w.Version = &next
			if delta := deltaOf(latest.Content, next.Content); len(delta) > 0 {
				if w.Update, err = r.content.Edit(delta); err != nil {
					return errorx.Wrap(err, "edit the document's content", errorx.KindInternal)
				}
			}
		} else if decision == nil {
			return nil
		}
		revision, err := s.repository.Write(ctx, w)
		if err != nil {
			return err
		}
		r.revision = revision
		if w.Update != nil {
			r.updates++
		}
		if w.Version != nil {
			r.latest = next.Number
			s.mark(id, next.Author)
			if w.Update != nil {
				s.emit(Event{Kind: EventUpdate, Document: id, Update: w.Update})
			}
		}
		s.emit(Event{Kind: EventChanged, Document: id})
		if r.updates > compactAfter {
			return s.compact(ctx, id, r)
		}
		return nil
	})
	s.release(id)
	if err != nil {
		return Document{}, err
	}
	return s.repository.Get(ctx, id)
}

// mark records that participant changed the document through the hub
// now. The caller holds mu.
func (s *service) mark(id, participant string) {
	if s.wrote[id] == nil {
		s.wrote[id] = map[string]time.Time{}
	}
	s.wrote[id][participant] = s.now().UTC()
}

// writer answers the participant id, which writes as itself: a group
// resolves to its lead, which is not who wrote.
func (s *service) writer(ctx context.Context, id string) (participant.Participant, error) {
	p, err := s.participants.Resolve(ctx, id)
	if errors.Is(err, participant.ErrUnknown) {
		return participant.Participant{}, fmt.Errorf("%w: %q is none", ErrAuthor, id)
	}
	if err != nil {
		return participant.Participant{}, errorx.Wrap(err, fmt.Sprintf("find the writer %q", id))
	}
	if p.ID != id {
		return participant.Participant{}, fmt.Errorf("%w: %q is a group", ErrAuthor, id)
	}
	return p, nil
}

// mayEdit says why editor may not change the document id directly, if
// it may not.
func (s *service) mayEdit(ctx context.Context, editor, id string) error {
	level, err := s.Access(ctx, editor, id)
	if err != nil {
		return err
	}
	if level != LevelEdit {
		return ErrSuggestOnly
	}
	return nil
}
