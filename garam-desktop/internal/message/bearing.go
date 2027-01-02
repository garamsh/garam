package message

import "context"

// Bearing is the marks of some words, and where all that MarkOutside stands
// for among them was written by the writers of one repository of
// GitHub's, its number (ADR-0506 decision 4, ADR-0510). Such a mark is
// narrow. It counts as MarkOutside wherever Writers is not read.
type Bearing struct {
	Marks   Marks
	Writers int64
}

// Narrow says whether the mark of outside words is narrow.
func (s Bearing) Narrow() bool { return s.Marks.Outside() && s.Writers != 0 }

// And is the words of s and of o together. Their mark stays narrow only
// where every outside word among them is of one repository's writers.
func (s Bearing) And(o Bearing) Bearing {
	writers := s.Writers
	switch {
	case !o.Marks.Outside():
	case !s.Marks.Outside():
		writers = o.Writers
	case o.Writers != s.Writers:
		writers = 0
	}
	all := Bearing{Marks: s.Marks | o.Marks}
	if all.Marks.Outside() {
		all.Writers = writers
	}
	return all
}

// Covers says whether s already bears all that o does. The marks alone
// do not tell a narrow mark from the broad one it has become.
func (s Bearing) Covers(o Bearing) bool { return s.And(o) == s }

// narrow says whether said is marked narrowly and bot has a sandbox: a
// bot with none counts a narrow mark as any other.
func (s *service) narrow(ctx context.Context, bot string, said Bearing) (bool, error) {
	if !said.Narrow() {
		return false, nil
	}
	open, err := s.unsandboxed(ctx, bot)
	return err == nil && !open, err
}
