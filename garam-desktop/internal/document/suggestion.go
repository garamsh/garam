package document

import (
	"context"
	"crypto/rand"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/lib/errorx"
)

func (s *service) Suggest(ctx context.Context, author string, ns NewSuggestion) (Suggestion, error) {
	if _, err := s.writer(ctx, author); err != nil {
		return Suggestion{}, err
	}
	if err := validNote(ns.Note); err != nil {
		return Suggestion{}, err
	}
	latest, err := s.Get(ctx, ns.Document)
	if err != nil {
		return Suggestion{}, err
	}
	number := ns.Version
	if number == 0 {
		number = latest.Version
	}
	base, err := s.repository.Version(ctx, ns.Document, number)
	if err != nil {
		return Suggestion{}, err
	}
	at, old, err := place(base.Content, ns)
	if err != nil {
		return Suggestion{}, err
	}
	made := Suggestion{
		ID: rand.Text(), Document: ns.Document, Author: author, Version: number,
		Old: old, New: ns.New, At: at, Note: ns.Note, State: StateOpen, CreatedAt: s.now().UTC(),
	}
	changed, err := made.applied(base.Content)
	if err != nil {
		return Suggestion{}, err
	}
	if changed == base.Content {
		return Suggestion{}, ErrNoChange
	}
	if err := s.repository.AddSuggestion(ctx, made); err != nil {
		return Suggestion{}, err
	}
	s.touched(ns.Document, author)
	made.Place = made.placed(base.Content, changed, latest.Content)
	return made, nil
}

func (s *service) Suggestions(ctx context.Context, id string) ([]Suggestion, error) {
	set, err := s.SuggestionsAt(ctx, id)
	return set.Suggestions, err
}

func (s *service) SuggestionsAt(ctx context.Context, id string) (SuggestionSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkpoint(ctx, id); err != nil {
		return SuggestionSet{}, err
	}
	var set SuggestionSet
	err := s.inRoom(ctx, id, func(r *room) (err error) {
		vector, err := r.content.StateVector()
		if err != nil {
			return errorx.Wrap(err, "read the document's state", errorx.KindInternal)
		}
		snapshot, err := r.content.Snapshot()
		if err != nil {
			return errorx.Wrap(err, "read the document's state", errorx.KindInternal)
		}
		set = SuggestionSet{Version: r.latest, StateVector: vector, Snapshot: snapshot}
		set.Suggestions, err = s.placedSuggestions(ctx, id, r.latest)
		return err
	})
	s.release(id)
	return set, err
}

// placedSuggestions answers the open suggestions on the document id,
// each placed in the content of its version latest.
func (s *service) placedSuggestions(ctx context.Context, id string, latest int) ([]Suggestion, error) {
	current, err := s.repository.Version(ctx, id, latest)
	if err != nil {
		return nil, err
	}
	all, err := s.repository.Suggestions(ctx, id)
	if err != nil {
		return nil, err
	}
	bases := map[int]string{}
	for i, sg := range all {
		base, ok := bases[sg.Version]
		if !ok {
			v, err := s.repository.Version(ctx, id, sg.Version)
			if err != nil {
				return nil, err
			}
			base, bases[sg.Version] = v.Content, v.Content
		}
		changed, err := sg.applied(base)
		if err != nil {
			return nil, err
		}
		all[i].Place = sg.placed(base, changed, current.Content)
	}
	return all, nil
}

// Suggestion implements Service.
func (s *service) Suggestion(ctx context.Context, id string) (Suggestion, error) {
	return s.repository.Suggestion(ctx, id)
}

func (s *service) DecideSuggestion(ctx context.Context, decider, id string, accept bool) (Suggestion, error) {
	sg, err := s.repository.Suggestion(ctx, id)
	if err != nil {
		return Suggestion{}, err
	}
	if sg.State != StateOpen {
		return Suggestion{}, ErrDecided
	}
	decision := Decision{Suggestion: id, State: StateAccepted, By: decider, At: s.now().UTC()}
	if !accept {
		if err := s.refuse(ctx, decider, sg.Author, sg.Document, &decision); err != nil {
			return Suggestion{}, err
		}
		return s.repository.Suggestion(ctx, id)
	}
	if err := s.mayEdit(ctx, decider, sg.Document); err != nil {
		return Suggestion{}, err
	}
	base, err := s.repository.Version(ctx, sg.Document, sg.Version)
	if err != nil {
		return Suggestion{}, err
	}
	changed, err := sg.applied(base.Content)
	if err != nil {
		return Suggestion{}, err
	}
	_, err = s.commit(ctx, sg.Document, &decision, func(latest Version) (Version, error) {
		merged, ok := rebase(base.Content, changed, latest.Content)
		if !ok {
			return Version{}, ErrConflict
		}
		next := latest.next(KindSuggestion, decider)
		next.From, next.Source, next.Content = sg.Author, sg.ID, merged
		return next, nil
	})
	if err != nil {
		return Suggestion{}, err
	}
	return s.repository.Suggestion(ctx, id)
}

// refuse closes a suggestion or copy author wrote, as decider: its
// author withdraws it, and one who edits the document refuses it.
func (s *service) refuse(ctx context.Context, decider, author, document string, d *Decision) error {
	if _, err := s.writer(ctx, decider); err != nil {
		return err
	}
	d.State = StateWithdrawn
	if decider != author {
		if err := s.mayEdit(ctx, decider, document); err != nil {
			return err
		}
		d.State = StateRefused
	}
	if err := s.repository.Decide(ctx, *d); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(Event{Kind: EventChanged, Document: document})
	return nil
}

// applied is base, the content of the suggestion's version, with the
// suggestion made.
func (sg Suggestion) applied(base string) (string, error) {
	before, _, after, ok := cut(base, sg.At)
	if !ok {
		return "", ErrOld
	}
	changed := before + sg.New + after
	if err := validContent(changed); err != nil {
		return "", err
	}
	return changed, nil
}

// place finds the span a new suggestion replaces in base, and its text.
func place(base string, ns NewSuggestion) (Range, string, error) {
	if ns.At != nil {
		_, inside, _, ok := cut(base, *ns.At)
		if !ok {
			return Range{}, "", ErrOld
		}
		return *ns.At, inside, nil
	}
	if ns.Old == "" || strings.Count(base, ns.Old) != 1 {
		return Range{}, "", ErrOld
	}
	start := units(base[:strings.Index(base, ns.Old)])
	return Range{Start: start, End: start + units(ns.Old)}, ns.Old, nil
}

// placed is where the suggestion's span of base now stands in current:
// none where its change no longer merges or current already holds it.
func (sg Suggestion) placed(base, changed, current string) *Range {
	merged, ok := rebase(base, changed, current)
	if !ok || merged == current {
		return nil
	}
	before, inside, _, ok := cut(base, sg.At)
	if !ok {
		return nil
	}
	start, ok := moved(equalRuns(base, current), len(base), len(before), len(before)+len(inside))
	if !ok {
		return nil
	}
	at := units(current[:start])
	return &Range{Start: at, End: at + units(inside)}
}

// touched shows participant editing the document now.
func (s *service) touched(id, participant string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mark(id, participant)
	s.emit(Event{Kind: EventChanged, Document: id})
}

func validNote(note string) error {
	if !text(note) || utf8.RuneCountInString(note) > MaxNoteRunes {
		return ErrNote
	}
	return nil
}
