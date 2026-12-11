package document

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (s *service) Folders(ctx context.Context) ([]Folder, []Rule, error) {
	folders, err := s.repository.Folders(ctx)
	if err != nil {
		return nil, nil, err
	}
	rules, err := s.repository.Rules(ctx)
	if err != nil {
		return nil, nil, err
	}
	top := []Rule{}
	for i := range folders {
		folders[i].Rules = []Rule{}
	}
	for _, r := range rules {
		if r.Folder == "" {
			top = append(top, r)
			continue
		}
		if i := slices.IndexFunc(folders, func(f Folder) bool { return f.ID == r.Folder }); i >= 0 {
			folders[i].Rules = append(folders[i].Rules, r)
		}
	}
	return folders, top, nil
}

func (s *service) CreateFolder(ctx context.Context, creator string, f NewFolder) (Folder, error) {
	name, err := folderName(f.Name)
	if err != nil {
		return Folder{}, err
	}
	if _, err := s.writer(ctx, creator); err != nil {
		return Folder{}, err
	}
	if err := s.folderExists(ctx, f.Parent); err != nil {
		return Folder{}, err
	}
	made := Folder{
		ID: rand.Text(), Name: name, Parent: f.Parent, Creator: creator,
		CreatedAt: s.now().UTC(), Rules: []Rule{},
	}
	if err := s.repository.AddFolder(ctx, made); err != nil {
		return Folder{}, err
	}
	return made, nil
}

func (s *service) ChangeFolder(ctx context.Context, actor, id string, f NewFolder) (Folder, error) {
	if actor != participant.OwnerID {
		return Folder{}, ErrOwnerOnly
	}
	name, err := folderName(f.Name)
	if err != nil {
		return Folder{}, err
	}
	folders, err := s.repository.Folders(ctx)
	if err != nil {
		return Folder{}, err
	}
	if f.Parent != "" && !slices.ContainsFunc(folders, func(g Folder) bool { return g.ID == f.Parent }) {
		return Folder{}, ErrUnknownFolder
	}
	for at := f.Parent; at != ""; at = parentOf(folders, at) {
		if at == id {
			return Folder{}, ErrFolderLoop
		}
	}
	changed, err := s.repository.ChangeFolder(ctx, id, func(g *Folder) error {
		g.Name, g.Parent = name, f.Parent
		return nil
	})
	if err != nil {
		return Folder{}, err
	}
	s.emitAll()
	return changed, nil
}

func (s *service) RemoveFolder(ctx context.Context, actor, id string) error {
	if actor != participant.OwnerID {
		return ErrOwnerOnly
	}
	return s.repository.RemoveFolder(ctx, id)
}

func (s *service) SetRule(ctx context.Context, actor string, r Rule) error {
	if actor != participant.OwnerID {
		return ErrOwnerOnly
	}
	if r.Level != "" && r.Level != LevelEdit && r.Level != LevelSuggest {
		return ErrLevel
	}
	if _, err := s.writer(ctx, r.Participant); err != nil {
		return err
	}
	if err := s.folderExists(ctx, r.Folder); err != nil {
		return err
	}
	if err := s.repository.SetRule(ctx, r); err != nil {
		return err
	}
	s.emitAll()
	return nil
}

func (s *service) Move(ctx context.Context, actor, id, folder string) (Summary, error) {
	if actor != participant.OwnerID {
		return Summary{}, ErrOwnerOnly
	}
	if err := s.folderExists(ctx, folder); err != nil {
		return Summary{}, err
	}
	moved, err := s.repository.Move(ctx, id, folder)
	if err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(Event{Kind: EventChanged, Document: id})
	return moved, nil
}

// Access decides a participant's level in a document from the rules of
// its folders, nearest first: a rule naming the participant there is
// its level. Where none does, the participant edits a document it
// created and anything in a folder it created; else the owner edits,
// and a bot suggests (ADR-0228).
func (s *service) Access(ctx context.Context, who, id string) (Level, error) {
	p, err := s.writer(ctx, who)
	if err != nil {
		return "", err
	}
	d, err := s.repository.Get(ctx, id)
	if err != nil {
		return "", err
	}
	folders, err := s.repository.Folders(ctx)
	if err != nil {
		return "", err
	}
	rules, err := s.repository.Rules(ctx)
	if err != nil {
		return "", err
	}
	chain := []string{}
	for at := d.Folder; at != ""; at = parentOf(folders, at) {
		chain = append(chain, at)
	}
	chain = append(chain, "")
	for _, folder := range chain {
		if i := slices.IndexFunc(rules, func(r Rule) bool {
			return r.Folder == folder && r.Participant == who
		}); i >= 0 {
			return rules[i].Level, nil
		}
	}
	own := d.Author == who || slices.ContainsFunc(folders, func(f Folder) bool {
		return f.Creator == who && slices.Contains(chain, f.ID)
	})
	if own || p.Kind == participant.KindPerson {
		return LevelEdit, nil
	}
	return LevelSuggest, nil
}

// folderExists says why folder is no folder, empty being the top.
func (s *service) folderExists(ctx context.Context, folder string) error {
	if folder == "" {
		return nil
	}
	folders, err := s.repository.Folders(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(folders, func(f Folder) bool { return f.ID == folder }) {
		return ErrUnknownFolder
	}
	return nil
}

// emitAll tells the watchers every document may have changed, as a
// change to the folders or their rules does.
func (s *service) emitAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(Event{Kind: EventChanged})
}

// parentOf is the folder id is in, empty at the top or for one unknown.
func parentOf(folders []Folder, id string) string {
	if i := slices.IndexFunc(folders, func(f Folder) bool { return f.ID == id }); i >= 0 {
		return folders[i].Parent
	}
	return ""
}

func folderName(name string) (string, error) {
	if !text(name) {
		return "", ErrEncoding
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxTitleRunes || strings.ContainsAny(name, "\n\r\t") {
		return "", ErrFolderName
	}
	return name, nil
}
