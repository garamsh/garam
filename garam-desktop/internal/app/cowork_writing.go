package app

import "github.com/garamsh/garam/garam-desktop/internal/document"

// The page's draft store of a space, over what the PC keeps (ADR-0440).
// account is who the page reads an organization's space as; the
// person's own space has none.

// KeepWriting keeps the record of a page's unsaved writing.
func (s *CoworkUnsentService) KeepWriting(space, account string, writing document.Writing) (document.Keeping, error) {
	if writing.ID == "" || writing.Page == "" {
		return document.KeptNot, errNamelessWriting
	}
	return s.store.KeepWriting(space, account, writing)
}

// DropWriting forgets one record.
func (s *CoworkUnsentService) DropWriting(space, account, id string) error {
	return s.store.DropWriting(space, account, id)
}

// Writings answers the records of a page, oldest first.
func (s *CoworkUnsentService) Writings(space, account, page string) ([]document.Writing, error) {
	return s.store.Writings(space, account, page)
}

// WritingPages answers the pages with unsaved writing.
func (s *CoworkUnsentService) WritingPages(space, account string) ([]document.WritingPage, error) {
	return s.store.WritingPages(space, account)
}

// DiscardWriting forgets all that is kept of a page.
func (s *CoworkUnsentService) DiscardWriting(space, account, page string) error {
	return s.store.DiscardWriting(space, account, page)
}

// WritingAccess says whether the page is the person's to write.
func (s *CoworkUnsentService) WritingAccess(space, account, page string, writes bool) (bool, error) {
	return s.store.WritingAccess(space, account, page, writes)
}
