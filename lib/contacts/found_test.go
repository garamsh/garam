package contacts_test

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/contacts"
)

// size is how many entries the made organization holds, and page how
// many are answered.
const (
	size = 10_000
	page = 5
)

// made is an organization's contacts, and which duty each entry has.
type made struct {
	entries []contacts.Entry
	duty    map[string]int
}

func pick(r *rand.Rand, of []string) string { return of[r.Intn(len(of))] }

// in is a team of an entry, named by itself.
func in(product string) []contacts.Team {
	return []contacts.Team{{ID: product, Name: product}}
}

// everyTeam are the teams of an asker from whom none is kept.
var everyTeam = func() map[string]bool {
	teams := map[string]bool{}
	for _, product := range products {
		teams[product] = true
	}
	return teams
}()

// organization makes size entries from one seed: a bot, a team and a
// person for each duty and then others that do none of them. bilingual
// writes the introduction of a duty in both languages, where otherwise
// it is in the one its domain names.
func organization(bilingual bool) made {
	r := rand.New(rand.NewSource(7))
	m := made{duty: map[string]int{}}
	add := func(e contacts.Entry) {
		e.ID = fmt.Sprintf("%05d", len(m.entries))
		m.entries = append(m.entries, e)
	}
	for i, d := range domains {
		about := []string{d.ko, d.en, d.ko + " / " + d.en}[d.lang]
		if bilingual {
			about = d.ko + " / " + d.en
		}
		for k, word := range []string{"봇", "팀", "담당"} {
			add(contacts.Entry{
				Name: fmt.Sprintf("%s-%02d", word, i), About: about, Teams: in(pick(r, products)),
				Team: k == 1, ByOrganization: k < 2,
			})
			m.duty[m.entries[len(m.entries)-1].ID] = i
		}
	}
	for len(m.entries) < size {
		m.entries = append(m.entries, other(r, len(m.entries)))
	}
	return m
}

// other makes an entry that has none of the duties.
func other(r *rand.Rand, n int) contacts.Entry {
	product := pick(r, products)
	e := contacts.Entry{ID: fmt.Sprintf("%05d", n), Teams: in(product)}
	if r.Intn(5) < 3 {
		e.About = product + " " + pick(r, fillKo) + pick(r, []string{
			" 담당", " 업무를 맡습니다. 필요하면 연락하세요.", " 요청을 처리합니다.", " 문의에 답합니다.", " 문제를 확인합니다.",
		})
	} else {
		e.About = pick(r, []string{"Handles ", "Answers questions about ", "Owner of ", "Reviews ", "Runs "}) +
			pick(r, fillEn) + " for " + product
	}
	switch kind := r.Intn(100); {
	case kind < 50:
		e.Name = product + "-" + pick(r, []string{"도우미", "비서", "bot", "agent", "지킴이"}) + fmt.Sprint(r.Intn(900)+100)
		e.ByOrganization = n%2 == 0
	case kind < 80:
		e.Name = pick(r, family) + pick(r, given1) + pick(r, given2)
	case kind < 97:
		e.Name = pick(r, english1) + " " + pick(r, english2)
	default:
		e.Name = product + " " + fmt.Sprint(r.Intn(90)+10) + "팀"
		e.Team, e.ByOrganization = true, true
	}
	return e
}

// question is a query and what answers it.
type question struct {
	wordings []string
	right    func(id string) bool
}

const (
	wholeName   = "a whole name"
	swappedName = "a name with two letters swapped"
	sameWords   = "the introduction's words in another form"
	otherWords  = "other words of the same meaning"
	bothTongues = "the introduction's words and the other language's"
	otherTongue = "the other language alone"
	theTrouble  = "the trouble and not the duty"
	threeOthers = "three wordings, none the introduction's"
	namesAsked  = 100
	perDuty     = 3
)

// questions asks for every duty in every way, and for namesAsked names
// that one entry alone bears.
func questions(m made) map[string][]question {
	out := map[string][]question{}
	for i, d := range domains {
		right := func(id string) bool { duty, has := m.duty[id]; return has && duty == i }
		for way, wordings := range map[string][]string{
			sameWords: {d.same}, otherWords: {d.para}, otherTongue: {d.cross}, bothTongues: {d.same + " " + d.cross},
			theTrouble: {d.trouble}, threeOthers: {d.para, d.cross, d.trouble},
		} {
			out[way] = append(out[way], question{wordings, right})
		}
	}
	bearers := map[string]int{}
	for _, e := range m.entries {
		bearers[e.Name]++
	}
	r := rand.New(rand.NewSource(11))
	unnamed := perDuty * len(domains)
	for len(out[wholeName]) < namesAsked {
		e := m.entries[unnamed+r.Intn(size-unnamed)]
		if bearers[e.Name] > 1 {
			continue
		}
		right := func(id string) bool { return id == e.ID }
		out[wholeName] = append(out[wholeName], question{[]string{e.Name}, right})
		swapped := []rune(e.Name)
		k := 1 + r.Intn(len(swapped)-1)
		swapped[k-1], swapped[k] = swapped[k], swapped[k-1]
		out[swappedName] = append(out[swappedName], question{[]string{string(swapped)}, right})
	}
	return out
}

func answer(ix *contacts.Index, q question) []contacts.Found {
	return contacts.Page(ix.Find(contacts.Query{Wordings: q.wordings, Teams: everyTeam}), page)
}

// The shares are those garam-server ADR-0394 records, its errata
// included. A share is the questions of a hundred whose answer is on
// the page.
func TestShareFound(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		bilingual bool
		want      map[string]int
	}{
		"introductions in one language": {false, map[string]int{
			wholeName: 100, swappedName: 88, sameWords: 100, otherWords: 35,
			bothTongues: 100, otherTongue: 12, theTrouble: 12, threeOthers: 40,
		}},
		"introductions in both languages": {true, map[string]int{
			wholeName: 100, swappedName: 88, sameWords: 100, otherWords: 35,
			bothTongues: 100, otherTongue: 60, theTrouble: 12, threeOthers: 80,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := organization(tt.bilingual)
			ix := contacts.NewIndex(m.entries)
			got := map[string]int{}
			for way, asked := range questions(m) {
				found := 0
				for _, q := range asked {
					if slices.ContainsFunc(answer(ix, q), func(f contacts.Found) bool { return q.right(f.ID) }) {
						found++
					}
				}
				got[way] = 100 * found / len(asked)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// A member who names a bot of theirs with the very words somebody will
// ask for gains nothing on who does the work.
func TestNameTakenFromTheQuestionIsNeverClose(t *testing.T) {
	t.Parallel()
	m := organization(false)
	asked := questions(m)
	taken := map[string]bool{}
	for i, d := range domains {
		for j, words := range []string{d.same, d.para, d.cross, d.same + " " + d.cross, d.trouble} {
			id := fmt.Sprintf("taken-%d-%d", i, j)
			taken[id] = true
			m.entries = append(m.entries, contacts.Entry{ID: id, Name: words})
		}
	}
	ix := contacts.NewIndex(m.entries)
	for way, qs := range asked {
		for _, q := range qs {
			all := ix.Find(contacts.Query{Wordings: q.wordings, Teams: everyTeam})
			for _, f := range all {
				require.False(t, taken[f.ID] && f.Match == contacts.Close, "%s: %v", way, q.wordings)
			}
			if way == sameWords || way == bothTongues {
				require.NotEmpty(t, all)
				require.False(t, taken[all[0].ID], "%s: %v", way, q.wordings)
			}
		}
	}
}

func BenchmarkFind(b *testing.B) {
	m := organization(false)
	ix := contacts.NewIndex(m.entries)
	for name, wordings := range map[string][]string{
		"one wording":   {domains[0].same},
		"five wordings": {domains[0].same, domains[0].para, domains[0].cross, domains[0].trouble, domains[1].same},
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				ix.Find(contacts.Query{Wordings: wordings, Teams: everyTeam})
			}
		})
	}
}

func BenchmarkNewIndex(b *testing.B) {
	m := organization(false)
	for b.Loop() {
		contacts.NewIndex(m.entries)
	}
}

var (
	family   = strings.Fields("김 이 박 최 정 강 조 윤 장 임 한 오 서 신 권 황 안 송 류 홍")
	given1   = strings.Fields("민 서 지 도 하 예 수 현 은 태 유 재 성 영 주 나 다 시 연 준")
	given2   = strings.Fields("준 연 우 윤 아 진 호 은 빈 영 원 희 석 림 솔 혁 경 현 미 람")
	english1 = strings.Fields("Alice Ben Carla David Emma Frank Grace Hugo Irene Jack" +
		" Karen Leo Mina Noah Olga Peter Quinn Rosa Sam Tina")
	english2 = strings.Fields("Anders Brown Costa Dahl Evans Fischer Garcia Hansen Ivanov Jones" +
		" Keller Lopez Meyer Nguyen Olsen Patel Reed Silva Turner Weber")
)
