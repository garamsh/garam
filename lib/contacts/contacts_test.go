package contacts_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/contacts"
)

func ids(found []contacts.Found) []string {
	out := []string{}
	for _, f := range found {
		out = append(out, f.ID)
	}
	return out
}

func TestMatch(t *testing.T) {
	t.Parallel()
	refunds := contacts.Entry{ID: "x", Name: "Mina", About: "환불 요청을 심사하고 처리합니다."}
	for name, tt := range map[string]struct {
		entry contacts.Entry
		query string
		want  contacts.Match
	}{
		"the work it does":            {refunds, "환불 심사", contacts.Close},
		"a particle more":             {refunds, "환불을 심사", contacts.Close},
		"no space":                    {refunds, "환불심사", contacts.Close},
		"some of the work":            {refunds, "환불 정책 번역", contacts.Loose},
		"nothing of it":               {refunds, "주차 등록", ""},
		"a common word alone":         {refunds, "담당자", ""},
		"nothing asked":               {refunds, "  ", ""},
		"signs alone":                 {refunds, "?!", ""},
		"its name":                    {refunds, "mina", contacts.Name},
		"its name in wide letters":    {refunds, "ＭＩＮＡ", contacts.Name},
		"the start of its name":       {refunds, "min", contacts.Name},
		"a letter left out":           {refunds, "mna", contacts.Name},
		"a letter put in":             {refunds, "minna", contacts.Name},
		"a letter changed":            {refunds, "mima", contacts.Name},
		"two neighbours swapped":      {refunds, "mnia", contacts.Name},
		"two letters changed":         {refunds, "nima", ""},
		"a name that says the work":   {contacts.Entry{ID: "x", Name: "환불 심사"}, "환불 심사", contacts.Name},
		"a team that says the work":   {contacts.Entry{ID: "x", Name: "Mina", Teams: []contacts.Team{{ID: "t", Name: "환불 심사"}}}, "환불 심사", contacts.Close},
		"an English ending":           {contacts.Entry{ID: "x", About: "Reviews refunds"}, "refund review", contacts.Close},
		"no name and nothing it does": {contacts.Entry{ID: "x"}, "mina", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found := contacts.NewIndex([]contacts.Entry{tt.entry}).Find(contacts.Query{
				Wordings: []string{tt.query}, Teams: map[string]bool{"t": true},
			})
			if tt.want == "" {
				assert.Empty(t, found)
				return
			}
			if assert.Len(t, found, 1) {
				assert.Equal(t, tt.want, found[0].Match)
			}
		})
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	const work = "환불 심사"
	for name, tt := range map[string]struct {
		entries []contacts.Entry
		query   contacts.Query
		want    []string
	}{
		"the organization's words, then a member's, then the rest": {
			entries: []contacts.Entry{
				{ID: "member named so", Name: work},
				{ID: "organization named so", Name: work, ByOrganization: true},
				{ID: "member does it", About: work},
				{ID: "organization does it", About: work, ByOrganization: true},
			},
			want: []string{"organization does it", "member does it", "organization named so", "member named so"},
		},
		"a member's name adds nothing to what they do": {
			entries: []contacts.Entry{{ID: "b", Name: work, About: work}, {ID: "a", About: work, Name: "ㄱ"}},
			query:   contacts.Query{Recent: map[string]time.Time{"a": now}},
			want:    []string{"a", "b"},
		},
		"own, then the latest spoken to, then a team, then by name": {
			entries: []contacts.Entry{
				{ID: "1", Name: "나", About: work},
				{ID: "2", Name: "가", About: work},
				{ID: "3", Name: "team", About: work, Team: true},
				{ID: "4", Name: "before", About: work},
				{ID: "5", Name: "lately", About: work},
				{ID: "6", Name: "own", About: work},
			},
			query: contacts.Query{
				Own:    map[string]bool{"6": true},
				Recent: map[string]time.Time{"4": now.Add(-time.Hour), "5": now},
			},
			want: []string{"6", "5", "4", "3", "2", "1"},
		},
		"a better fit before one's own": {
			entries: []contacts.Entry{{ID: "own", About: "환불"}, {ID: "fits", About: work}},
			query:   contacts.Query{Own: map[string]bool{"own": true}},
			want:    []string{"fits", "own"},
		},
		"the best of several wordings": {
			entries: []contacts.Entry{{ID: "en", About: "refund review"}, {ID: "ko", About: "환불"}},
			query:   contacts.Query{Wordings: []string{work, "refund review"}},
			want:    []string{"en", "ko"},
		},
		"only those among which it looks": {
			entries: []contacts.Entry{{ID: "a", About: work}, {ID: "b", About: work}},
			query:   contacts.Query{Among: func(id string) bool { return id == "b" }},
			want:    []string{"b"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if tt.query.Wordings == nil {
				tt.query.Wordings = []string{work}
			}
			assert.Equal(t, tt.want, ids(contacts.NewIndex(tt.entries).Find(tt.query)))
		})
	}
}

// What is found, how it fits and in what order is what it would be were
// nobody in a team the asker may not see the members of.
func TestATeamTheAskerMayNotSeeFindsNobody(t *testing.T) {
	t.Parallel()
	refunds, payments := contacts.Team{ID: "refunds", Name: "환불 심사"}, contacts.Team{ID: "payments", Name: "Payments"}
	entries := func(teams ...contacts.Team) []contacts.Entry {
		return []contacts.Entry{
			{ID: "in it", Name: "Mina", Teams: teams},
			{ID: "in it and does some", Name: "Noah", About: "환불", Teams: teams},
			{ID: "does it", Name: "Olga", About: "환불 심사 문의"},
		}
	}
	ix := contacts.NewIndex(entries(refunds, payments))
	wordings := []string{"환불 심사", "주차"}
	require.Equal(t, []string{"refunds"}, ix.TeamsNamed(wordings...))

	inNone := contacts.NewIndex(entries()).Find(contacts.Query{Wordings: wordings})
	assert.Equal(t, []string{"does it", "in it and does some"}, ids(inNone))
	for name, teams := range map[string]map[string]bool{"none": nil, "another": {"payments": true}} {
		assert.Equal(t, inNone, ix.Find(contacts.Query{Wordings: wordings, Teams: teams}), name)
	}

	seen := ix.Find(contacts.Query{Wordings: wordings, Teams: map[string]bool{"refunds": true}})
	require.Len(t, seen, 3)
	for _, f := range seen {
		assert.Equal(t, contacts.Close, f.Match, f.ID)
	}
}

func TestTeamsNamed(t *testing.T) {
	t.Parallel()
	entries := []contacts.Entry{{ID: "a", Teams: []contacts.Team{
		{ID: "payments", Name: "Payments team"}, {ID: "refunds", Name: "환불 심사 팀"}, {ID: "refund desk", Name: "환불 창구"},
	}}}
	for i := range 250 {
		id := fmt.Sprintf("web %03d", i)
		entries = append(entries, contacts.Entry{ID: id, Teams: []contacts.Team{{ID: id, Name: "Web"}}})
	}
	entries = append(entries, contacts.Entry{ID: "z", Teams: []contacts.Team{{ID: "web shop", Name: "Web Shop"}}})
	ix := contacts.NewIndex(entries)
	for name, tt := range map[string]struct {
		wordings []string
		want     []string
	}{
		"the one that holds most first":     {[]string{"환불 심사"}, []string{"refunds", "refund desk"}},
		"of any wording":                    {[]string{"환불 심사", "payment"}, []string{"payments", "refunds", "refund desk"}},
		"none for a word every duty shares": {[]string{"팀", "team"}, nil},
		"such a word beside another counts": {[]string{"환불 팀"}, []string{"refunds", "refund desk"}},
		"none for what no team is called":   {[]string{"주차"}, nil},
		"none where nothing is asked":       {[]string{" "}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ix.TeamsNamed(tt.wordings...))
		})
	}
	named := ix.TeamsNamed("web shop")
	assert.Len(t, named, 200)
	assert.Equal(t, []string{"web shop", "web 000"}, named[:2], "the best is not cut")
}

// A word that stands in an entry's introduction and in the names of two
// of its teams is no more of the query than it is in one of them.
func TestAPieceCountsOnceForAnEntry(t *testing.T) {
	t.Parallel()
	ix := contacts.NewIndex([]contacts.Entry{{
		ID: "a", About: "환불", Teams: []contacts.Team{{ID: "1", Name: "환불"}, {ID: "2", Name: "환불"}},
	}})
	found := ix.Find(contacts.Query{Wordings: []string{"환불 주차 번역"}, Teams: map[string]bool{"1": true, "2": true}})
	require.Len(t, found, 1)
	assert.Equal(t, contacts.Loose, found[0].Match)
}

func TestPageKeepsTheBestNamed(t *testing.T) {
	t.Parallel()
	entries := []contacts.Entry{{ID: "called so", Name: "refund"}, {ID: "called nearly so", Name: "refund desk"}}
	for _, id := range []string{"a", "b", "c", "d"} {
		entries = append(entries, contacts.Entry{ID: id, About: "refund", ByOrganization: true})
	}
	found := contacts.NewIndex(entries).Find(contacts.Query{Wordings: []string{"refund"}})
	for name, tt := range map[string]struct {
		n    int
		want []string
	}{
		"none":              {0, []string{}},
		"one":               {1, []string{"called so"}},
		"it would fall out": {3, []string{"a", "b", "called so"}},
		"it is on the page": {5, []string{"a", "b", "c", "d", "called so"}},
		"more than all":     {9, []string{"a", "b", "c", "d", "called so", "called nearly so"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ids(contacts.Page(found, tt.n)))
			assert.Len(t, found, len(entries))
		})
	}
}

func TestPageKeepsTwoOfOneName(t *testing.T) {
	t.Parallel()
	entries := []contacts.Entry{{ID: "kim 1", Name: "refund"}, {ID: "kim 2", Name: "refund"}, {ID: "kim 3", Name: "refund"}}
	for _, id := range []string{"a", "b", "c", "d"} {
		entries = append(entries, contacts.Entry{ID: id, About: "refund", ByOrganization: true})
	}
	ix := contacts.NewIndex(entries)
	found := ix.Find(contacts.Query{Wordings: []string{"refund"}})
	for name, tt := range map[string]struct {
		n    int
		want []string
	}{
		"one place":              {1, []string{"kim 1"}},
		"both would fall out":    {4, []string{"a", "b", "kim 1", "kim 2"}},
		"one is on the page":     {5, []string{"a", "b", "c", "kim 1", "kim 2"}},
		"no third keeps a place": {6, []string{"a", "b", "c", "d", "kim 1", "kim 2"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ids(contacts.Page(found, tt.n)))
		})
	}
	assert.ElementsMatch(t, []string{"kim 2", "kim 3"}, ix.LookAlikes("kim 1"))
}

func TestCommonWordsAloneAreNeverClose(t *testing.T) {
	t.Parallel()
	ix := contacts.NewIndex([]contacts.Entry{{ID: "a", About: "refund 담당 team", ByOrganization: true}})
	for query, want := range map[string]contacts.Match{
		"담당": contacts.Loose, "team": contacts.Loose, "담당 team": contacts.Loose, "refund team": contacts.Close,
	} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			found := ix.Find(contacts.Query{Wordings: []string{query}})
			require.Len(t, found, 1)
			assert.Equal(t, want, found[0].Match)
		})
	}
}

func TestLookAlikes(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		a, b  string
		alike bool
	}{
		"the same":              {"Release Bot", "Release Bot", true},
		"case, space and signs": {"Release Bot", "release-bot", true},
		"width":                 {"Release", "Ｒｅｌｅａｓｅ", true},
		"a letter of no width":  {"Release", "Rel\u200bease", true},
		"a mark laid over":      {"Release", "Rele\u0332ase", true},
		"an accent":             {"Andre", "Andr\u00e9", true},
		"a Hangul filler":       {"홍길동", "홍길동\u3164", true},
		"a halfwidth filler":    {"홍길동", "홍\uffa0길동", true},
		"a leading filler":      {"홍길동", "\u115f홍길동", true},
		"a voiced kana":         {"\u304b", "\u304c", false},
		"a Cyrillic letter":     {"Release", "Rel\u0435ase", true},
		"a Greek capital":       {"Bot", "\u0392ot", true},
		"o and zero":            {"Bot", "B0t", true},
		"l, i and one":          {"Bill", "B1Il", true},
		"another name":          {"Release", "Relapse", false},
		"another syllable":      {"결제", "결재", false},
		"neither a letter":      {"!!", "??", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ix := contacts.NewIndex([]contacts.Entry{{ID: "a", Name: tt.a}, {ID: "b", Name: tt.b}})
			if tt.alike {
				assert.Equal(t, []string{"b"}, ix.LookAlikes("a"))
				assert.Equal(t, []string{"a"}, ix.LookAlikes("b"))
				return
			}
			assert.Empty(t, ix.LookAlikes("a"))
			assert.Empty(t, ix.LookAlikes("nobody"))
		})
	}
}
