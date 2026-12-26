package app

import (
	"context"
	"io"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
	"github.com/garamsh/garam/garam-desktop/internal/skill/github"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

// SkillList is garam's list of public skills, as skill/catalog holds it.
type SkillList interface {
	Get() catalog.List
	Addable(id string) (catalog.Item, error)
	Freshen(ctx context.Context) error
	Read(ctx context.Context) error
}

// SkillFetcher fetches a skill from GitHub, as skill/github does.
type SkillFetcher interface {
	Fetch(ctx context.Context, a github.Address, chosen string) (github.Found, error)
}

// SkillSources are where a skill is added from.
type SkillSources struct {
	List   SkillList
	GitHub SkillFetcher
	// PickFile asks the person for a file, and answers an empty path
	// where they choose none.
	PickFile func() (string, error)
	// Tongue is the language a public skill is named in.
	Tongue func(context.Context) Tongue
	// Orgs applies a public skill to an organization.
	Orgs organization.PublicSkillDirectory
	// Applied reads an organization's skill for the person's own bots.
	Applied skill.Organizations
	// Listed names an organization this PC lists, which alone a skill is
	// turned on from.
	Listed interface {
		Named(ctx context.Context, org string) (string, error)
	}
}

// shownSkills is how many shown texts are held to be added.
const shownSkills = 20

var (
	errFileKind = errorx.NewWithCode(errorx.KindInvalidArgument, "skill.fileKind",
		"a skill is a .md or .txt file", nil)
	errFileRead = errorx.NewWithCode(errorx.KindInvalidArgument, "skill.fileRead",
		"the file was not read", nil)
)

// PublicSkill is an entry of the public list, and whether it is kept.
type PublicSkill struct {
	catalog.Item
	Added bool `json:"added"`
	// Seen is handed back to add it.
	Seen string `json:"seen"`
}

// PublicSkills is the public list as it was last read.
type PublicSkills struct {
	Items []PublicSkill `json:"items"`
	// ReadAt is when it was read, and zero where it never was.
	ReadAt time.Time     `json:"readAt"`
	State  catalog.State `json:"state"`
}

// PublicRef is an entry of the public list as it was shown.
type PublicRef struct {
	ID   string `json:"id"`
	Seen string `json:"seen"`
}

// Import is where a text that is not of the public list is from: a
// GitHub address, or a file the person picks.
type Import struct {
	Kind skill.Kind `json:"kind"`
	URL  string     `json:"url"`
	// Path is the SKILL.md of the repository, where one was chosen.
	Path string `json:"path"`
}

// SkillPreview is a text shown before it is added.
type SkillPreview struct {
	From    Import       `json:"from"`
	Name    string       `json:"name"`
	Summary string       `json:"summary"`
	Body    string       `json:"body"`
	Seen    string       `json:"seen"`
	Source  skill.Source `json:"source"`
	// CommitNamed is an address that named the commit itself: it is not
	// known to be on a branch of the repository, and may be a fork's.
	CommitNamed bool `json:"commitNamed"`
}

// SkillImport answers a Preview: the text, or the paths of the skills
// to choose one of, and neither where no file was picked.
type SkillImport struct {
	Preview *SkillPreview `json:"preview,omitempty"`
	Choose  []string      `json:"choose,omitempty"`
}

// OwnSkill is a skill the person keeps, and the newer version of it.
type OwnSkill struct {
	skill.Skill
	// Seen is that of a public skill's entry of the list where the list
	// still holds the version kept, whatever language it was added in.
	Seen  string      `json:"seen"`
	Newer *NewerSkill `json:"newer,omitempty"`
}

// NewerSkill is a later version of a public skill than the one kept.
type NewerSkill struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	Seen    string `json:"seen"`
}

type shownSkill struct {
	from    Import
	seen    string
	content skill.Content
}

// Public answers the public list, read again where the last read is
// old enough. A read that fails answers the last one.
func (s *SkillService) Public(ctx context.Context) (PublicSkills, error) {
	if err := s.from.List.Freshen(ctx); err != nil {
		slog.WarnContext(ctx, "the list of public skills was not read", "error", err)
	}
	list := s.from.List.Get()
	kept, err := s.skills.List(ctx)
	if err != nil {
		return PublicSkills{}, err
	}
	tongue := s.from.Tongue(ctx)
	out := PublicSkills{Items: make([]PublicSkill, len(list.Items)), ReadAt: list.ReadAt, State: list.State}
	for i, item := range list.Items {
		out.Items[i] = PublicSkill{
			Item: item, Seen: skill.Seen(inTongue(item, tongue).Draft, item.Version),
			Added: slices.ContainsFunc(kept, func(one skill.Skill) bool {
				return one.Kind == skill.KindPublic && one.Source.ID == item.ID
			}),
		}
	}
	return out, nil
}

// ReadPublic reads the public list anew, for a person who asked, however
// lately it was tried.
func (s *SkillService) ReadPublic(ctx context.Context) error {
	return s.from.List.Read(ctx)
}

// AddPublic keeps the skill of the public list that was shown. One the
// list holds otherwise by now is refused as changed.
func (s *SkillService) AddPublic(ctx context.Context, of PublicRef, t skill.Target) (skill.Skill, error) {
	item, err := s.from.List.Addable(of.ID)
	if err != nil {
		return skill.Skill{}, err
	}
	content := inTongue(item, s.from.Tongue(ctx))
	if skill.Seen(content.Draft, item.Version) != of.Seen {
		return skill.Skill{}, skill.ErrChanged
	}
	return s.skills.Add(ctx, content, t)
}

// TakesPublic says whether the server account is signed in to applies a
// public skill to an organization.
func (s *SkillService) TakesPublic(ctx context.Context, account string) (bool, error) {
	return s.from.Orgs.TakesPublic(ctx, account)
}

// AddPublicToOrg applies the skill of the public list that was shown to
// the organization, as account. One the list holds otherwise by now is
// refused as changed.
func (s *SkillService) AddPublicToOrg(ctx context.Context, account, org string, of PublicRef, t organization.SkillTarget) error {
	item, err := s.from.List.Addable(of.ID)
	if err != nil {
		return err
	}
	tongue := s.from.Tongue(ctx)
	if skill.Seen(inTongue(item, tongue).Draft, item.Version) != of.Seen {
		return skill.ErrChanged
	}
	language := "en"
	if tongue == Korean {
		language = "ko"
	}
	return s.from.Orgs.AddPublic(ctx, account, org, organization.PublicAddition{
		Skill: item.ID, Version: item.Version, SHA256: item.SHA256, Language: language, Target: t,
	})
}

// TakeVersion puts the list's version of a public skill in the place of
// the kept one. seen is that of the version the person was shown.
func (s *SkillService) TakeVersion(ctx context.Context, id, seen string) (skill.Skill, error) {
	kept, err := s.skills.List(ctx)
	if err != nil {
		return skill.Skill{}, err
	}
	i := slices.IndexFunc(kept, func(one skill.Skill) bool { return one.ID == id })
	if i < 0 {
		return skill.Skill{}, skill.ErrUnknown
	}
	if kept[i].Kind != skill.KindPublic {
		return skill.Skill{}, skill.ErrKind
	}
	item, err := s.from.List.Addable(kept[i].Source.ID)
	if err != nil {
		return skill.Skill{}, err
	}
	if item.Version <= kept[i].Source.Version {
		return skill.Skill{}, skill.ErrChanged
	}
	return s.skills.TakeNew(ctx, id, inTongue(item, s.from.Tongue(ctx)), seen)
}

// Preview answers the text of a GitHub address or of a file the person
// picks, and keeps nothing.
func (s *SkillService) Preview(ctx context.Context, from Import) (SkillImport, error) {
	var content skill.Content
	var commitNamed bool
	switch from.Kind {
	case skill.KindFile:
		file, err := s.from.PickFile()
		if err != nil || file == "" {
			return SkillImport{}, err
		}
		raw, err := skillFileAt(file)
		if err != nil {
			return SkillImport{}, err
		}
		base := filepath.Base(file)
		// The name is shown as where the text is from.
		if !skilltext.Plain(base) {
			return SkillImport{}, errFileRead
		}
		content, err = imported(raw, strings.TrimSuffix(base, filepath.Ext(base)),
			skill.KindFile, skill.Source{Path: base})
		if err != nil {
			return SkillImport{}, err
		}
		from = Import{Kind: skill.KindFile}
	case skill.KindGitHub:
		address, err := github.Parse(from.URL)
		if err != nil {
			return SkillImport{}, err
		}
		found, err := s.from.GitHub.Fetch(ctx, address, from.Path)
		if err != nil || found.File == nil {
			return SkillImport{Choose: found.Choices}, err
		}
		f := found.File
		// A file with no name is called after its folder.
		folder := path.Base(path.Dir(f.Path))
		if folder == "." {
			folder = address.Repo
		}
		content, err = imported(f.Content, folder, skill.KindGitHub, skill.Source{
			URL: f.Repository, Path: f.Path, Commit: f.Commit, Author: f.Owner, Left: f.Left,
		})
		if err != nil {
			return SkillImport{}, err
		}
		from.Path, commitNamed = f.Path, f.CommitNamed
	default:
		return SkillImport{}, skill.ErrKind
	}
	seen := skill.Seen(content.Draft, content.Source.Version)
	s.remember(shownSkill{from: from, seen: seen, content: content})
	return SkillImport{Preview: &SkillPreview{
		From: from, Name: content.Name, Summary: content.Summary, Body: content.Body, Seen: seen,
		Source: content.Source, CommitNamed: commitNamed,
	}}, nil
}

// AddPreviewed keeps what Preview showed as from, by its Seen. What was
// not shown is refused as changed.
func (s *SkillService) AddPreviewed(ctx context.Context, from Import, seen string, t skill.Target) (skill.Skill, error) {
	s.mu.Lock()
	i := slices.IndexFunc(s.shown, func(one shownSkill) bool { return one.from == from && one.seen == seen })
	var content skill.Content
	if i >= 0 {
		content = s.shown[i].content
	}
	s.mu.Unlock()
	if i < 0 {
		return skill.Skill{}, skill.ErrChanged
	}
	return s.skills.Add(ctx, content, t)
}

// remember holds what was shown, in the place of an earlier showing of
// the same.
func (s *SkillService) remember(shown shownSkill) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shown = slices.DeleteFunc(s.shown, func(one shownSkill) bool {
		return one.from == shown.from && one.seen == shown.seen
	})
	s.shown = append(s.shown, shown)
	s.shown = s.shown[max(0, len(s.shown)-shownSkills):]
}

// skillFileAt reads the file the person picked, within the bounds of a
// skill.
func skillFileAt(file string) ([]byte, error) {
	if ext := strings.ToLower(filepath.Ext(file)); ext != ".md" && ext != ".txt" {
		return nil, errFileKind
	}
	f, err := openPicked(file)
	if err != nil {
		return nil, errFileRead
	}
	defer func() { _ = f.Close() }()
	// What is open is what is read, whatever the name leads to by now. A
	// pipe or a device holds no file's text.
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errFileRead
	}
	const most = skilltext.MaxBodyBytes + skilltext.MaxHeadBytes
	raw, err := io.ReadAll(io.LimitReader(f, most+1))
	switch {
	case err != nil:
		return nil, errFileRead
	case len(raw) > most:
		return nil, github.ErrBig
	}
	return raw, nil
}

// imported answers a SKILL.md as it would be kept, named name where its
// head names none.
func imported(raw []byte, name string, kind skill.Kind, source skill.Source) (skill.Content, error) {
	text, err := skilltext.Parse(raw)
	if err != nil {
		return skill.Content{}, skill.Refused(err)
	}
	if text.Name == "" {
		text.Name = name
	}
	draft := skill.Canonical(skill.Draft{Name: text.Name, Summary: text.Summary, Body: text.Body})
	text = skilltext.Text{Name: draft.Name, Summary: draft.Summary, Body: draft.Body}
	if err := skilltext.Check(text); err != nil {
		return skill.Content{}, skill.Refused(err)
	}
	return skill.Content{Draft: draft, Kind: kind, Source: source}, nil
}

// inTongue answers item as it is kept, named in tongue.
func inTongue(item catalog.Item, tongue Tongue) skill.Content {
	name, summary := item.Name.En, item.Summary.En
	if tongue == Korean {
		name, summary = item.Name.Ko, item.Summary.Ko
	}
	return skill.Content{
		Draft: skill.Canonical(skill.Draft{Name: name, Summary: summary, Body: item.Body}),
		Kind:  skill.KindPublic,
		Source: skill.Source{
			ID: item.ID, URL: item.Source.Repository, Path: item.Source.Path, Commit: item.Source.Commit,
			Version: item.Version, Author: item.Source.Author,
			License: item.License.SPDX, LicenseText: item.License.Text, Left: item.Left,
		},
	}
}

// entryOf answers the list's entry of the public skill kept.
func entryOf(listed []catalog.Item, kept skill.Skill) (catalog.Item, bool) {
	if kept.Kind != skill.KindPublic {
		return catalog.Item{}, false
	}
	i := slices.IndexFunc(listed, func(one catalog.Item) bool { return one.ID == kept.Source.ID })
	if i < 0 {
		return catalog.Item{}, false
	}
	return listed[i], true
}

// newerThan answers the list's entry of a later version than kept.
func newerThan(listed []catalog.Item, kept skill.Skill) (catalog.Item, bool) {
	item, found := entryOf(listed, kept)
	if !found || item.Version <= kept.Source.Version {
		return catalog.Item{}, false
	}
	return item, true
}

// skillListEvery is how often the public list is read while the app
// runs.
const skillListEvery = time.Hour

// KeepSkillList reads the public list now and then every hour until ctx
// ends, by sleep.
func KeepSkillList(ctx context.Context, list SkillList, sleep func(context.Context, time.Duration) error) {
	for {
		if err := list.Read(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "the list of public skills was not read", "error", err)
		}
		if sleep(ctx, skillListEvery) != nil {
			return
		}
	}
}
