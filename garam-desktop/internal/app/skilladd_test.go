package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	"github.com/garamsh/garam/garam-desktop/internal/skill"
	"github.com/garamsh/garam/garam-desktop/internal/skill/catalog"
	"github.com/garamsh/garam/garam-desktop/internal/skill/github"
	skillsqlite "github.com/garamsh/garam/garam-desktop/internal/skill/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/skilltext"
)

type publicList struct {
	list  catalog.List
	reads int
}

func (l *publicList) Get() catalog.List { return l.list }

func (l *publicList) Addable(id string) (catalog.Item, error) {
	if l.list.State != catalog.Current {
		return catalog.Item{}, catalog.ErrOld
	}
	for _, one := range l.list.Items {
		if one.ID == id {
			return one, nil
		}
	}
	return catalog.Item{}, catalog.ErrNotListed
}

func (l *publicList) Freshen(context.Context) error { return nil }

func (l *publicList) Read(context.Context) error {
	l.reads++
	return nil
}

type fetched struct {
	found github.Found
	asked []string
}

func (f *fetched) Fetch(_ context.Context, a github.Address, chosen string) (github.Found, error) {
	f.asked = append(f.asked, a.URL()+" "+chosen)
	return f.found, nil
}

func publicItem(version int, body string) catalog.Item {
	return catalog.Item{
		ID: "mail", Version: version,
		Name: catalog.Words{Ko: "메일", En: "Mail"}, Summary: catalog.Words{Ko: "답장", En: "Replies"},
		Body: body, SHA256: skilltext.Sum(body), Left: 1,
		Source:  catalog.Source{Author: "A", Repository: "https://github.com/a/b", Path: "c", Commit: "d"},
		License: catalog.License{SPDX: "Apache-2.0", Text: "the licence"},
	}
}

// seenOf is the value the screen is answered for item in English.
func seenOf(item catalog.Item) string {
	return skill.Seen(skill.Draft{Name: item.Name.En, Summary: item.Summary.En, Body: item.Body}, item.Version)
}

func refOf(item catalog.Item) app.PublicRef {
	return app.PublicRef{ID: item.ID, Seen: seenOf(item)}
}

func skillService(t *testing.T, from app.SkillSources) *app.SkillService {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	kept := skill.NewService(skillsqlite.New(db),
		func(context.Context, string) (bool, error) { return true, nil }, time.Now)
	if from.List == nil {
		from.List = &publicList{}
	}
	if from.Tongue == nil {
		from.Tongue = func(context.Context) app.Tongue { return app.English }
	}
	return app.NewSkillService(kept, from)
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	code, _, ok := errorx.CodeOf(err)
	require.True(t, ok, "%v has no code", err)
	return code
}

func TestAddPublic_AddsTheVersionThatWasShownAlone(t *testing.T) {
	first := publicItem(1, "First.\n")
	list := &publicList{list: catalog.List{Items: []catalog.Item{first}, State: catalog.Current}}
	s := skillService(t, app.SkillSources{
		List: list, Tongue: func(context.Context) app.Tongue { return app.Korean },
	})

	before, err := s.Public(t.Context())
	require.NoError(t, err)
	of := app.PublicRef{ID: "mail", Seen: before.Items[0].Seen}
	// What the list says of the entry changes after it was shown.
	for why, change := range map[string]func(*catalog.Item){
		"another name":    func(i *catalog.Item) { i.Name.Ko = "다른 이름" },
		"another summary": func(i *catalog.Item) { i.Summary.Ko = "다른 소개" },
		"another text":    func(i *catalog.Item) { i.Body = "Another.\n" },
		"another version": func(i *catalog.Item) { i.Version = 2 },
	} {
		changed := first
		change(&changed)
		list.list.Items = []catalog.Item{changed}
		_, err := s.AddPublic(t.Context(), of, skill.Target{AllBots: true})
		assert.ErrorIs(t, err, skill.ErrChanged, why)
	}
	list.list.Items = []catalog.Item{first}
	_, err = s.AddPublic(t.Context(), app.PublicRef{ID: "gone", Seen: of.Seen}, skill.Target{})
	assert.ErrorIs(t, err, catalog.ErrNotListed)
	list.list.State = catalog.Old
	_, err = s.AddPublic(t.Context(), of, skill.Target{})
	assert.ErrorIs(t, err, catalog.ErrOld)
	none, err := s.Skills(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	list.list.State = catalog.Current
	added, err := s.AddPublic(t.Context(), of, skill.Target{AllBots: true})
	require.NoError(t, err)
	assert.Equal(t, "메일", added.Name)
	assert.Equal(t, "답장", added.Summary)
	assert.Equal(t, skill.Source{
		ID: "mail", URL: "https://github.com/a/b", Path: "c", Commit: "d", Version: 1, Author: "A",
		License: "Apache-2.0", LicenseText: "the licence", Left: 1,
	}, added.Source)

	shown, err := s.Public(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.PublicSkill{{Item: first, Added: true, Seen: of.Seen}}, shown.Items)
}

func TestSkills_MarksANewerVersionAndTakesItWhenAsked(t *testing.T) {
	first, second := publicItem(1, "First.\n"), publicItem(2, "Second.\n")
	list := &publicList{list: catalog.List{Items: []catalog.Item{first}, State: catalog.Current}}
	s := skillService(t, app.SkillSources{List: list})
	added, err := s.AddPublic(t.Context(), refOf(first), skill.Target{AllBots: true})
	require.NoError(t, err)

	kept, err := s.Skills(t.Context())
	require.NoError(t, err)
	assert.Nil(t, kept[0].Newer)
	_, err = s.TakeVersion(t.Context(), added.ID, seenOf(first))
	assert.ErrorIs(t, err, skill.ErrChanged, "there is no newer one")

	list.list.Items = []catalog.Item{second}
	kept, err = s.Skills(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "First.\n", kept[0].Body, "nothing changes by itself")
	assert.Equal(t, &app.NewerSkill{
		Version: 2, Name: "Mail", Summary: "Replies", Body: "Second.\n", Seen: seenOf(second),
	}, kept[0].Newer)

	renamed := second
	renamed.Name.En = "Another"
	list.list.Items = []catalog.Item{renamed}
	_, err = s.TakeVersion(t.Context(), added.ID, kept[0].Newer.Seen)
	assert.ErrorIs(t, err, skill.ErrChanged, "the name is not the one that was shown")
	list.list.Items = []catalog.Item{second}
	taken, err := s.TakeVersion(t.Context(), added.ID, kept[0].Newer.Seen)
	require.NoError(t, err)
	assert.Equal(t, "Second.\n", taken.Body)
	assert.Equal(t, 2, taken.Source.Version)

	list.list.Items = nil
	kept, err = s.Skills(t.Context())
	require.NoError(t, err)
	require.Len(t, kept, 1, "what was added stays when it leaves the list")
	assert.Nil(t, kept[0].Newer)
}

func TestPreview_KeepsNothingAndAddsTheTextThatWasShown(t *testing.T) {
	commit := strings.Repeat("a", 40)
	fetch := &fetched{found: github.Found{File: &github.File{
		Repository: "https://github.com/a/b", Owner: "a", Path: "skills/reply/SKILL.md", Commit: commit,
		Content: []byte("---\ndescription: When to reply\n---\nReply.\n"), Left: 3, CommitNamed: true,
	}}}
	s := skillService(t, app.SkillSources{GitHub: fetch})
	asked := app.Import{Kind: skill.KindGitHub, URL: "https://github.com/a/b"}

	got, err := s.Preview(t.Context(), asked)
	require.NoError(t, err)
	from := app.Import{Kind: skill.KindGitHub, URL: asked.URL, Path: "skills/reply/SKILL.md"}
	source := skill.Source{URL: asked.URL, Path: from.Path, Commit: commit, Author: "a", Left: 3}
	assert.Equal(t, &app.SkillPreview{
		From: from, Name: "reply", Summary: "When to reply", Body: "Reply.\n",
		Seen:   skill.Seen(skill.Draft{Name: "reply", Summary: "When to reply", Body: "Reply.\n"}, 0),
		Source: source, CommitNamed: true,
	}, got.Preview)
	kept, err := s.Skills(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)

	for why, other := range map[string]struct {
		from app.Import
		sum  string
	}{
		"another text":    {from, skill.Seen(skill.Draft{Name: "other", Body: "Reply.\n"}, 0)},
		"another address": {app.Import{Kind: skill.KindGitHub, URL: "https://github.com/a/c", Path: from.Path}, got.Preview.Seen},
		"a file":          {app.Import{Kind: skill.KindFile}, got.Preview.Seen},
	} {
		_, err := s.AddPreviewed(t.Context(), other.from, other.sum, skill.Target{AllBots: true})
		assert.ErrorIs(t, err, skill.ErrChanged, why)
	}
	added, err := s.AddPreviewed(t.Context(), from, got.Preview.Seen, skill.Target{AllBots: true})
	require.NoError(t, err)
	assert.Equal(t, skill.KindGitHub, added.Kind)
	assert.Equal(t, source, added.Source)

	fetch.found = github.Found{Choices: []string{"a/SKILL.md", "b/SKILL.md"}}
	got, err = s.Preview(t.Context(), asked)
	require.NoError(t, err)
	assert.Equal(t, app.SkillImport{Choose: fetch.found.Choices}, got)

	_, err = s.Preview(t.Context(), app.Import{Kind: skill.KindGitHub, URL: "https://example.com/a/b"})
	assert.ErrorIs(t, err, github.ErrAddress)
}

func TestPreview_TakesAPickedFileByTheSameRules(t *testing.T) {
	dir := t.TempDir()
	var picked string
	s := skillService(t, app.SkillSources{PickFile: func() (string, error) { return picked, nil }})
	preview := func(name, content string) (app.SkillImport, error) {
		picked = filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(picked, []byte(content), 0o600))
		return s.Preview(t.Context(), app.Import{Kind: skill.KindFile})
	}

	got, err := preview("Reply.TXT", "Reply.\r\n")
	require.NoError(t, err)
	assert.Equal(t, "Reply", got.Preview.Name)
	assert.Equal(t, "Reply.\n", got.Preview.Body)
	assert.Equal(t, skill.Source{Path: "Reply.TXT"}, got.Preview.Source, "the folders it lies in are not kept")
	added, err := s.AddPreviewed(t.Context(), got.Preview.From, got.Preview.Seen, skill.Target{})
	require.NoError(t, err)
	assert.Equal(t, skill.KindFile, added.Kind)

	for why, refused := range map[string]struct{ name, content, code string }{
		"another kind of file":    {"run.sh", "x", "skill.fileKind"},
		"too large":               {"big.md", strings.Repeat("a", 80<<10), "skill.tooBig"},
		"a character nobody sees": {"odd.md", "one\na\u202eb\n", "skill.textLine"},
		"no text":                 {"empty.md", "", "skill.text"},
	} {
		_, err := preview(refused.name, refused.content)
		require.Error(t, err, why)
		assert.Equal(t, refused.code, codeOf(t, err), why)
	}

	_, err = preview("a\u202eb.md", "Text.\n")
	require.Error(t, err)
	assert.Equal(t, "skill.fileRead", codeOf(t, err), "the name is shown")

	// What is shown is what is kept, however the lines end.
	got, err = preview("ends.md", "one\r\r\ntwo\r\r\r\n")
	require.NoError(t, err)
	assert.Equal(t, "one\ntwo\n", got.Preview.Body)
	added, err = s.AddPreviewed(t.Context(), got.Preview.From, got.Preview.Seen, skill.Target{})
	require.NoError(t, err)
	assert.Equal(t, got.Preview.Body, added.Body)

	// Two showings of one text under two names are each added as shown.
	first, err := preview("same.md", "---\nname: First\n---\nSame.\n")
	require.NoError(t, err)
	_, err = preview("same.md", "---\nname: Second\n---\nSame.\n")
	require.NoError(t, err)
	added, err = s.AddPreviewed(t.Context(), first.Preview.From, first.Preview.Seen, skill.Target{})
	require.NoError(t, err)
	assert.Equal(t, "First", added.Name)

	// A device: what is read of one is not a file's text.
	picked = filepath.Join(dir, "device.md")
	require.NoError(t, os.Symlink(os.DevNull, picked))
	_, err = s.Preview(t.Context(), app.Import{Kind: skill.KindFile})
	assert.Equal(t, "skill.fileRead", codeOf(t, err))

	picked = ""
	got, err = s.Preview(t.Context(), app.Import{Kind: skill.KindFile})
	require.NoError(t, err)
	assert.Equal(t, app.SkillImport{}, got)
}

func TestKeepSkillList_ReadsAtOnceAndThenEveryHour(t *testing.T) {
	list := &publicList{}
	var waits []time.Duration
	app.KeepSkillList(t.Context(), list, func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		if len(waits) == 3 {
			return context.Canceled
		}
		return nil
	})
	assert.Equal(t, 3, list.reads)
	assert.Equal(t, []time.Duration{time.Hour, time.Hour, time.Hour}, waits)
}

// orgPublic is a server's public list as an organization takes from it.
type orgPublic struct {
	added []organization.PublicAddition
}

func (o *orgPublic) TakesPublic(context.Context, string) (bool, error) { return true, nil }

func (o *orgPublic) AddPublic(_ context.Context, _, _ string, of organization.PublicAddition) error {
	o.added = append(o.added, of)
	return nil
}

func TestAddPublicToOrg_AppliesTheEntryThatWasShownAlone(t *testing.T) {
	item := publicItem(3, "Body.\n")
	orgs := &orgPublic{}
	s := skillService(t, app.SkillSources{
		List:   &publicList{list: catalog.List{Items: []catalog.Item{item}, State: catalog.Current}},
		Tongue: func(context.Context) app.Tongue { return app.Korean },
		Orgs:   orgs,
	})
	shown, err := s.Public(t.Context())
	require.NoError(t, err)
	all := organization.SkillTarget{All: true}

	err = s.AddPublicToOrg(t.Context(), "kim", "acme", app.PublicRef{ID: item.ID, Seen: seenOf(item)}, all)
	assert.ErrorIs(t, err, skill.ErrChanged, "what was shown in another language")
	require.Empty(t, orgs.added)

	require.NoError(t, s.AddPublicToOrg(t.Context(), "kim", "acme",
		app.PublicRef{ID: item.ID, Seen: shown.Items[0].Seen}, all))

	assert.Equal(t, []organization.PublicAddition{{
		Skill: item.ID, Version: 3, SHA256: item.SHA256, Language: "ko", Target: all,
	}}, orgs.added)
}

func TestSkills_AnswersTheValueOfTheListForAKeptPublicSkill(t *testing.T) {
	item := publicItem(1, "Body.\n")
	tongue := app.English
	s := skillService(t, app.SkillSources{
		List:   &publicList{list: catalog.List{Items: []catalog.Item{item}, State: catalog.Current}},
		Tongue: func(context.Context) app.Tongue { return tongue },
	})
	_, err := s.AddPublic(t.Context(), refOf(item), skill.Target{AllBots: true})
	require.NoError(t, err)

	// The app now speaks another language than the skill was added in.
	tongue = app.Korean
	listed, err := s.Public(t.Context())
	require.NoError(t, err)
	kept, err := s.Skills(t.Context())
	require.NoError(t, err)

	assert.Equal(t, listed.Items[0].Seen, kept[0].Seen)
}
