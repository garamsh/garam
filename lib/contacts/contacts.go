// Package contacts finds a person, a bot or a team by its name or by
// the work it does, and says in what order to answer them (garam-server
// ADR-0394 decision 3). It reads no store and decides no permission.
package contacts

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// Entry is one person, bot or team as it is looked for.
type Entry struct {
	ID string
	// Name is empty for one that has none to show.
	Name string
	// About is its introduction.
	About string
	// Teams are those it is in, not those above.
	Teams []Team
	// Team says it is a team itself.
	Team bool
	// ByOrganization says its name and introduction are the
	// organization's words and not those of a member.
	ByOrganization bool
}

// Team is a team an entry is in.
type Team struct {
	ID   string
	Name string
}

// Match is how an entry fits a query.
type Match string

const (
	// Close is one whose introduction and teams hold half of what was
	// asked or more, a word that not every duty shares among it. A name never makes an entry Close, since whoever
	// bears it may have chosen it.
	Close Match = "close"
	// Loose is one that holds some of what was asked.
	Loose Match = "loose"
	// Name is one that is called so, which does not say that it does so.
	Name Match = "name"
)

// Found is an entry that answers a query.
type Found struct {
	ID    string
	Match Match
	name  hit
}

// Query is what is asked, and by whom as far as the order goes.
type Query struct {
	// Wordings each say the same thing in other words. An entry is as
	// good as the best of them finds it.
	Wordings []string
	// Teams are the IDs of the teams the asker may see the members of,
	// of those Index.TeamsNamed answers. An entry is found by no other
	// team of its, so what is found tells the asker of none.
	Teams map[string]bool
	// Own are the IDs of the asker's teams and of those in them, as far
	// as the asker may see it.
	Own map[string]bool
	// Recent are the IDs the asker exchanged something with lately, and
	// when last.
	Recent map[string]time.Time
	// Among keeps the entries it answers true for; nil keeps all.
	Among func(id string) bool
}

const (
	// floor is the score under which an entry is not answered, unless
	// its name is hit.
	floor = 0.15
	// closeAt is the score of an entry's work from which it is Close.
	closeAt = 0.5
	// nameShare is what of a query found in a name adds to a score.
	nameShare = 0.5
	// step is the difference of score that who the asker knows outweighs.
	step = 0.1
)

// The parts of an entry a piece stands in.
const (
	inName uint8 = 1 << iota
	inWork
)

type posting struct {
	entry int32
	parts uint8
}

type indexed struct {
	Entry
	folded string
	runes  []rune
}

// Index is a set of entries made ready to be searched. It is not
// changed after NewIndex, so any number of goroutines may search it at
// once.
type Index struct {
	entries []indexed
	byPiece map[string][]posting
	// teams has the teams entries are in by the pieces of their names.
	teams  map[string][]*team
	byLook map[string][]string
	looks  map[string]string
}

type team struct {
	id      string
	members []int32
}

// NewIndex prepares entries, whose IDs differ.
func NewIndex(entries []Entry) *Index {
	ix := &Index{
		entries: make([]indexed, len(entries)),
		byPiece: map[string][]posting{},
		teams:   map[string][]*team{},
		byLook:  map[string][]string{},
		looks:   make(map[string]string, len(entries)),
	}
	byID := map[string]*team{}
	for i, e := range entries {
		folded := strings.TrimSpace(fold(e.Name))
		ix.entries[i] = indexed{Entry: e, folded: folded, runes: []rune(folded)}
		parts := map[string]uint8{}
		for _, p := range pieces(e.Name) {
			parts[p.text] |= inName
		}
		for _, p := range pieces(e.About) {
			parts[p.text] |= inWork
		}
		for _, in := range e.Teams {
			t, ok := byID[in.ID]
			if !ok {
				t = &team{id: in.ID}
				byID[in.ID] = t
				for _, p := range pieces(in.Name) {
					ix.teams[p.text] = append(ix.teams[p.text], t)
				}
			}
			t.members = append(t.members, int32(i))
		}
		for text, in := range parts {
			ix.byPiece[text] = append(ix.byPiece[text], posting{int32(i), in})
		}
		if l := look(e.Name); l != "" {
			ix.byLook[l] = append(ix.byLook[l], e.ID)
			ix.looks[e.ID] = l
		}
	}
	return ix
}

// LookAlikes answers the IDs of the other entries whose name looks the
// same as that of id. Which of them the asker may see, and so whether
// id is marked alike, is its caller's to ask.
func (ix *Index) LookAlikes(id string) []string {
	return slices.DeleteFunc(slices.Clone(ix.byLook[ix.looks[id]]), func(other string) bool { return other == id })
}

// teamsAsked is the most teams TeamsNamed answers, so that a word in the
// names of many of them does not make a question of each.
const teamsAsked = 200

// TeamsNamed answers the IDs of the teams somebody is in whose name
// holds a piece of one of wordings, the one that holds most of it first
// and 200 at most. They are for its caller to ask which of them the
// asker may see the members of. A team named by nothing but words every
// duty shares is none of them.
func (ix *Index) TeamsNamed(wordings ...string) []string {
	most := map[string]float64{}
	for _, wording := range wordings {
		var total int
		held, telling := map[string]int{}, map[string]bool{}
		for _, p := range pieces(wording) {
			total += p.weight
			for _, t := range ix.teams[p.text] {
				held[t.id] += p.weight
				telling[t.id] = telling[t.id] || p.weight != weightCommon
			}
		}
		for id := range telling {
			if telling[id] {
				most[id] = max(most[id], float64(held[id])/float64(total))
			}
		}
	}
	named := slices.SortedFunc(maps.Keys(most), func(a, b string) int {
		return cmp.Or(cmp.Compare(most[b], most[a]), cmp.Compare(a, b))
	})
	return named[:min(len(named), teamsAsked)]
}

// rank is where an entry comes: a smaller one is answered before.
type rank int

const (
	closeByOrganization rank = iota
	closeByMember
	restByOrganization
	restByMember
)

type candidate struct {
	entry *indexed
	rank  rank
	match Match
	score float64
	name  hit
}

// Find answers every entry that fits q, the best first: what the
// organization says of its own comes before what a member says of
// theirs, and a name alone after all work that fits closely. Its caller
// leaves out those the asker may not see and cuts the page by Page.
func (ix *Index) Find(q Query) []Found {
	best := map[int32]candidate{}
	for _, wording := range q.Wordings {
		ix.search(wording, q, best)
	}
	found := make([]candidate, 0, len(best))
	for _, c := range best {
		found = append(found, c)
	}
	slices.SortFunc(found, q.compare)
	out := make([]Found, len(found))
	for i, c := range found {
		out[i] = Found{ID: c.entry.ID, Match: c.match, name: c.name}
	}
	return out
}

// Page cuts found, in Find's order, to its first n. The one whose name
// was hit best keeps the last place where it would fall out, so
// somebody asked for by name is answered however many do such work.
// Two bearing the whole name asked keep the last two, so that neither
// passes for the only one; no more, or names would push out the work.
func Page(found []Found, n int) []Found {
	if len(found) <= n || n < 1 {
		return found[:min(len(found), max(n, 0))]
	}
	kept := bestNamed(found)
	kept = kept[:min(len(kept), n)]
	page := make([]Found, 0, n)
	room := n - len(kept)
	for i, f := range found {
		switch {
		case slices.Contains(kept, i):
			page = append(page, f)
		case room > 0:
			page = append(page, f)
			room--
		}
	}
	return page
}

// bestNamed are the places in found of those whose names were hit best
// and are owed a place on a page, in order.
func bestNamed(found []Found) []int {
	var best hit
	for _, f := range found {
		best = max(best, f.name)
	}
	owed := 1
	switch best {
	case hitNothing:
		return nil
	case hitWhole:
		owed = 2
	}
	var places []int
	for i, f := range found {
		if f.name == best && len(places) < owed {
			places = append(places, i)
		}
	}
	return places
}

// search adds to best what one wording finds.
func (ix *Index) search(wording string, q Query, best map[int32]candidate) {
	var total int
	type held struct {
		all, name, work int
		// telling says its work holds more of the query than the words
		// every duty shares.
		telling bool
	}
	sums := make([]held, len(ix.entries))
	// A piece counts once for an entry, in however many of its parts and
	// teams it stands.
	parts := make([]uint8, len(ix.entries))
	var holding []int32
	add := func(entry int32, in uint8) {
		if parts[entry] == 0 {
			holding = append(holding, entry)
		}
		parts[entry] |= in
	}
	for _, p := range pieces(wording) {
		total += p.weight
		for _, at := range ix.byPiece[p.text] {
			add(at.entry, at.parts)
		}
		for _, t := range ix.teams[p.text] {
			if !q.Teams[t.id] {
				continue
			}
			for _, member := range t.members {
				add(member, inWork)
			}
		}
		for _, entry := range holding {
			s := &sums[entry]
			s.all += p.weight
			if parts[entry]&inName != 0 {
				s.name += p.weight
			}
			if parts[entry]&inWork != 0 {
				s.work += p.weight
				s.telling = s.telling || p.weight != weightCommon
			}
			parts[entry] = 0
		}
		holding = holding[:0]
	}
	share := func(sum int) float64 {
		if total == 0 {
			return 0
		}
		return float64(sum) / float64(total)
	}
	query := strings.TrimSpace(fold(wording))
	queryRunes := []rune(query)
	for i := range ix.entries {
		e := &ix.entries[i]
		c := candidate{entry: e, match: Loose, name: nameHit(query, e.folded, queryRunes, e.runes)}
		all, work := share(sums[i].all), share(sums[i].work)
		does := work >= closeAt && sums[i].telling
		if all < floor && c.name == hitNothing || q.Among != nil && !q.Among(e.ID) {
			continue
		}
		c.score = all + nameShare*share(sums[i].name) + float64(c.name)
		switch {
		case does && e.ByOrganization:
			c.rank, c.match = closeByOrganization, Close
		case does:
			// The name a member chose adds nothing here.
			c.rank, c.match, c.score = closeByMember, Close, work
		default:
			c.rank = restByMember
			if e.ByOrganization {
				c.rank = restByOrganization
			}
			if c.name > hitNothing {
				c.match = Name
			}
		}
		if b, ok := best[int32(i)]; ok {
			name := max(b.name, c.name)
			if b.rank < c.rank || b.rank == c.rank && b.score >= c.score {
				c = b
			}
			c.name = name
		}
		best[int32(i)] = c
	}
}

// compare orders two candidates: by rank, by score in steps, by whom
// the asker knows, and then by what is left to tell them apart.
func (q Query) compare(a, b candidate) int {
	return cmp.Or(
		cmp.Compare(a.rank, b.rank),
		cmp.Compare(steps(b.score), steps(a.score)),
		trueFirst(q.Own[a.entry.ID], q.Own[b.entry.ID]),
		q.Recent[b.entry.ID].Compare(q.Recent[a.entry.ID]),
		trueFirst(a.entry.Team, b.entry.Team),
		cmp.Compare(b.score, a.score),
		cmp.Compare(a.entry.folded, b.entry.folded),
		cmp.Compare(a.entry.ID, b.entry.ID),
	)
}

// steps counts the whole steps in a score, one that a float left just
// short of a step counted as reaching it.
func steps(score float64) int { return int(math.Floor(score/step + 1e-9)) }

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}
