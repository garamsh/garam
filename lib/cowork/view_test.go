package cowork_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

const (
	ana = "grn:acme/iam/user/ana"
	bo  = "grn:acme/iam/user/bo"
	loa = "grn:acme/iam/bot/loa"
)

var (
	notes    = cowork.Definition{ID: "notes", Name: "Notes", Kind: cowork.KindText}
	estimate = cowork.Definition{ID: "est", Name: "Estimate", Kind: cowork.KindNumber}
	approved = cowork.Definition{ID: "ok", Name: "Approved", Kind: cowork.KindCheckbox}
	seoul    = time.FixedZone("KST", 9*3600)
)

func day(s string) cowork.Value {
	d, _ := time.Parse(time.DateOnly, s)
	return cowork.DateValue(cowork.Date{Start: d, Day: true})
}

func at(s string) cowork.Value {
	t, _ := time.Parse(time.RFC3339, s)
	return cowork.DateValue(cowork.Date{Start: t})
}

// The children of a page as the mockup's table shows them, plus one
// with nothing set.
func children() []cowork.Row {
	return []cowork.Row{
		{ID: "a", Title: "Write the spec", Position: "a0", Values: cowork.Values{
			cowork.PropertyStatus:    cowork.StatusValue(cowork.StatusDoing),
			cowork.PropertyAssignee:  cowork.Person(ana),
			cowork.PropertyDue:       day("2026-12-22"),
			cowork.PropertyAttendees: cowork.People(ana, loa),
			"notes":                  cowork.Text("Draft in review"),
			"est":                    cowork.Number(3),
			"ok":                     cowork.Checkbox(true),
			"prio":                   cowork.Select("high"),
			cowork.PropertyRoom:      cowork.Relation("room1"),
		}},
		{ID: "b", Title: "Book the room", Position: "a1", Values: cowork.Values{
			cowork.PropertyStatus:   cowork.StatusValue(cowork.StatusPlanned),
			cowork.PropertyAssignee: cowork.Person(bo),
			cowork.PropertyDue:      day("2026-12-21"),
			cowork.PropertyWhen:     at("2026-12-21T10:00:00+09:00"),
			"notes":                 cowork.Text("Second floor"),
			"est":                   cowork.Number(1),
			"prio":                  cowork.Select("low"),
		}},
		{ID: "c", Title: "Ship it", Position: "a2", Values: cowork.Values{
			cowork.PropertyStatus:   cowork.StatusValue(cowork.StatusDone),
			cowork.PropertyAssignee: cowork.Person(loa),
			cowork.PropertyDue:      day("2026-12-24"),
			"est":                   cowork.Number(5),
			"ok":                    cowork.Checkbox(false),
		}},
		{ID: "d", Title: "", Position: "a3", Values: cowork.Values{}},
	}
}

func defs() cowork.Defined {
	s := sheetWith(notes, estimate, approved, priority)
	return cowork.Definitions(&s)
}

func ids(rows []cowork.Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func filter(t *testing.T, ctx cowork.Context, conditions ...cowork.Condition) []string {
	t.Helper()
	q, err := cowork.Query{Filter: conditions}.Compile(defs(), ctx)
	require.NoError(t, err)
	return ids(q.Apply(children()))
}

func cond(p cowork.PropertyID, op cowork.Operator, value string) cowork.Condition {
	c := cowork.Condition{Property: p, Operator: op}
	if value != "" {
		c.Value = json.RawMessage(value)
	}
	return c
}

func TestQueryApply_FiltersByEachOperatorItsKindAllows(t *testing.T) {
	asAna := cowork.Context{Me: ana, Location: seoul}
	tests := []struct {
		name string
		cond cowork.Condition
		want []string
	}{
		{"text is, ignoring case", cond("notes", cowork.OperatorIs, `"second floor"`), []string{"b"}},
		{"text is not", cond("notes", cowork.OperatorIsNot, `"Second floor"`), []string{"a", "c", "d"}},
		{"text contains, ignoring case", cond("notes", cowork.OperatorContains, `"REVIEW"`), []string{"a"}},
		{"text does not contain", cond("notes", cowork.OperatorDoesNotContain, `"floor"`), []string{"a", "c", "d"}},
		{"title contains", cond(cowork.PropertyTitle, cowork.OperatorContains, `"the"`), []string{"a", "b"}},
		{"title is empty", cond(cowork.PropertyTitle, cowork.OperatorIsEmpty, ""), []string{"d"}},
		{"number is", cond("est", cowork.OperatorIs, `3`), []string{"a"}},
		{"number less than", cond("est", cowork.OperatorLessThan, `3`), []string{"b"}},
		{"number less or equal", cond("est", cowork.OperatorLessOrEqual, `3`), []string{"a", "b"}},
		{"number greater than", cond("est", cowork.OperatorGreaterThan, `3`), []string{"c"}},
		{"number greater or equal", cond("est", cowork.OperatorGreaterOrEqual, `3`), []string{"a", "c"}},
		{"checkbox is true", cond("ok", cowork.OperatorIs, `true`), []string{"a"}},
		{"checkbox is false, a page without one included", cond("ok", cowork.OperatorIs, `false`), []string{"b", "c", "d"}},
		{"status is", cond(cowork.PropertyStatus, cowork.OperatorIs, `"done"`), []string{"c"}},
		{"status is not", cond(cowork.PropertyStatus, cowork.OperatorIsNot, `"done"`), []string{"a", "b", "d"}},
		{"select is", cond("prio", cowork.OperatorIs, `"high"`), []string{"a"}},
		{"select is empty", cond("prio", cowork.OperatorIsEmpty, ""), []string{"c", "d"}},
		{"select is not empty", cond("prio", cowork.OperatorIsNotEmpty, ""), []string{"a", "b"}},
		{"person is", cond(cowork.PropertyAssignee, cowork.OperatorIs, `"`+bo+`"`), []string{"b"}},
		{"person is me", cond(cowork.PropertyAssignee, cowork.OperatorIs, `"me"`), []string{"a"}},
		{"person is not me", cond(cowork.PropertyAssignee, cowork.OperatorIsNot, `"me"`), []string{"b", "c", "d"}},
		{"people contains", cond(cowork.PropertyAttendees, cowork.OperatorContains, `"`+loa+`"`), []string{"a"}},
		{"people contains me", cond(cowork.PropertyAttendees, cowork.OperatorContains, `"me"`), []string{"a"}},
		{"people does not contain", cond(cowork.PropertyAttendees, cowork.OperatorDoesNotContain, `"`+loa+`"`), []string{"b", "c", "d"}},
		{"people is empty", cond(cowork.PropertyAttendees, cowork.OperatorIsEmpty, ""), []string{"b", "c", "d"}},
		{"date is a day", cond(cowork.PropertyDue, cowork.OperatorIs, `{"start":"2026-12-22"}`), []string{"a"}},
		{"date before", cond(cowork.PropertyDue, cowork.OperatorBefore, `{"start":"2026-12-22"}`), []string{"b"}},
		{"date on or before", cond(cowork.PropertyDue, cowork.OperatorOnOrBefore, `{"start":"2026-12-22"}`), []string{"a", "b"}},
		{"date after", cond(cowork.PropertyDue, cowork.OperatorAfter, `{"start":"2026-12-22"}`), []string{"c"}},
		{"date on or after", cond(cowork.PropertyDue, cowork.OperatorOnOrAfter, `{"start":"2026-12-22"}`), []string{"a", "c"}},
		{"date is empty", cond(cowork.PropertyDue, cowork.OperatorIsEmpty, ""), []string{"d"}},
		{"a time is on the day it falls on where the reader is",
			cond(cowork.PropertyWhen, cowork.OperatorIs, `{"start":"2026-12-21"}`), []string{"b"}},
		{"a time before a time", cond(cowork.PropertyWhen, cowork.OperatorBefore, `{"start":"2026-12-21T02:00:00Z"}`), []string{"b"}},
		{"relation is not empty", cond(cowork.PropertyRoom, cowork.OperatorIsNotEmpty, ""), []string{"a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, filter(t, asAna, tt.cond))
		})
	}
}

func TestQueryApply_JoinsConditionsByAnd(t *testing.T) {
	got := filter(t, cowork.Context{},
		cond(cowork.PropertyStatus, cowork.OperatorIsNot, `"done"`),
		cond("est", cowork.OperatorGreaterThan, `2`))
	assert.Equal(t, []string{"a"}, got)
}

func TestQueryApply_ReadsADayWhereTheReaderIs(t *testing.T) {
	// 10:00 in Seoul is 01:00 UTC on the same day, and 2026-12-20 in
	// Los Angeles.
	is21 := cond(cowork.PropertyWhen, cowork.OperatorIs, `{"start":"2026-12-21"}`)
	la, err := time.LoadLocation("America/Los_Angeles")
	require.NoError(t, err)

	assert.Equal(t, []string{"b"}, filter(t, cowork.Context{Location: seoul}, is21))
	assert.Equal(t, []string{}, filter(t, cowork.Context{Location: la}, is21))
}

func TestQueryCompile_RefusesAConditionItsKindDoesNotAllow(t *testing.T) {
	tests := []struct {
		name string
		cond cowork.Condition
	}{
		{"contains on a number", cond("est", cowork.OperatorContains, `"3"`)},
		{"less than on a status", cond(cowork.PropertyStatus, cowork.OperatorLessThan, `"done"`)},
		{"is on people", cond(cowork.PropertyAttendees, cowork.OperatorIs, `"`+ana+`"`)},
		{"is on a relation", cond(cowork.PropertyRoom, cowork.OperatorIs, `"room1"`)},
		{"a value of another kind", cond("est", cowork.OperatorIs, `"three"`)},
		{"an option the select lacks", cond("prio", cowork.OperatorIs, `"mid"`)},
		{"is without a value", cond("est", cowork.OperatorIs, "")},
		{"is empty with a value", cond("est", cowork.OperatorIsEmpty, `3`)},
		{"a property the page lacks", cond("gone", cowork.OperatorIsEmpty, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cowork.Query{Filter: []cowork.Condition{tt.cond}}.Compile(defs(), cowork.Context{})
			assert.ErrorIs(t, err, cowork.ErrFilter)
		})
	}
}

func sorted(t *testing.T, keys ...cowork.SortKey) []string {
	t.Helper()
	q, err := cowork.Query{Sort: keys}.Compile(defs(), cowork.Context{})
	require.NoError(t, err)
	return ids(q.Apply(children()))
}

func TestQueryApply_SortsByEachKindThatOrders(t *testing.T) {
	asc := func(p cowork.PropertyID) cowork.SortKey {
		return cowork.SortKey{Property: p, Direction: cowork.Ascending}
	}
	desc := func(p cowork.PropertyID) cowork.SortKey {
		return cowork.SortKey{Property: p, Direction: cowork.Descending}
	}

	assert.Equal(t, []string{"a", "b", "c", "d"}, sorted(t), "by position alone")
	assert.Equal(t, []string{"b", "c", "a", "d"}, sorted(t, asc(cowork.PropertyTitle)), "title")
	assert.Equal(t, []string{"b", "a", "c", "d"}, sorted(t, asc("est")), "number")
	assert.Equal(t, []string{"c", "a", "b", "d"}, sorted(t, desc("est")), "number descending, empty still last")
	assert.Equal(t, []string{"b", "a", "c", "d"}, sorted(t, asc(cowork.PropertyStatus)), "status in its order")
	assert.Equal(t, []string{"b", "a", "c", "d"}, sorted(t, asc(cowork.PropertyDue)), "date")
	assert.Equal(t, []string{"a", "b", "c", "d"}, sorted(t, asc("prio")), "select in its options' order")
	assert.Equal(t, []string{"c", "a", "b", "d"}, sorted(t, asc("ok")), "checkbox, false first")
	assert.Equal(t, []string{"c", "a", "b", "d"}, sorted(t, asc(cowork.PropertyAssignee)), "person, by identifier")
}

func TestQueryCompile_RefusesASortItCannotOrder(t *testing.T) {
	for name, key := range map[string]cowork.SortKey{
		"people":           {Property: cowork.PropertyAttendees, Direction: cowork.Ascending},
		"a relation":       {Property: cowork.PropertyRoom, Direction: cowork.Ascending},
		"no direction":     {Property: "est"},
		"an unknown field": {Property: "gone", Direction: cowork.Ascending},
	} {
		_, err := cowork.Query{Sort: []cowork.SortKey{key}}.Compile(defs(), cowork.Context{})
		assert.ErrorIs(t, err, cowork.ErrSort, name)
	}
	est := cowork.SortKey{Property: "est", Direction: cowork.Ascending}
	_, err := cowork.Query{Sort: []cowork.SortKey{est, est}}.Compile(defs(), cowork.Context{})
	assert.ErrorIs(t, err, cowork.ErrSort, "one property twice")
}

func TestGroupBy_GivesABoardAColumnPerStatusThenTheRest(t *testing.T) {
	groups := cowork.GroupBy(defs()[cowork.PropertyStatus], children())

	var got [][2]any
	for _, g := range groups {
		got = append(got, [2]any{g.Key, ids(g.Rows)})
	}
	assert.Equal(t, [][2]any{
		{"planned", []string{"b"}},
		{"doing", []string{"a"}},
		{"waiting", []string{}},
		{"review", []string{}},
		{"done", []string{"c"}},
		{"", []string{"d"}},
	}, got)
}

func TestGroupBy_FollowsASelectsOptions(t *testing.T) {
	groups := cowork.GroupBy(priority, children())

	require.Len(t, groups, 3)
	assert.Equal(t, "high", groups[0].Key)
	assert.Equal(t, []string{"a"}, ids(groups[0].Rows))
	assert.Equal(t, "low", groups[1].Key)
	assert.Equal(t, []string{"c", "d"}, ids(groups[2].Rows))
}

func TestWithin_KeepsWhatACalendarWeekShows(t *testing.T) {
	week := time.Date(2026, 12, 21, 0, 0, 0, 0, seoul)
	due := defs()[cowork.PropertyDue]

	assert.Equal(t, []string{"a", "b", "c"}, ids(cowork.Within(due, children(), week, week.AddDate(0, 0, 7), seoul)))
	assert.Equal(t, []string{"b"}, ids(cowork.Within(due, children(), week, week.AddDate(0, 0, 1), seoul)))
	assert.Equal(t, []string{"b"}, ids(cowork.Within(defs()[cowork.PropertyWhen], children(), week, week.AddDate(0, 0, 1), seoul)))
}

func TestCompiledPage_AnswersInPagesAndGoesOnAfterTheLastRowChanged(t *testing.T) {
	q, err := cowork.Query{Sort: []cowork.SortKey{{Property: "est", Direction: cowork.Ascending}}}.Compile(defs(), cowork.Context{})
	require.NoError(t, err)
	rows := q.Apply(children())

	first, next, err := q.Page(rows, "", 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"b", "a"}, ids(first))
	require.NotEmpty(t, next)

	unchanged, _, err := q.Page(rows, next, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"c", "d"}, ids(unchanged), "the last row answered is not repeated")

	// The last row answered is gone before the next page is read.
	without := q.Apply(children()[1:])
	second, end, err := q.Page(without, next, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"c", "d"}, ids(second))
	assert.Empty(t, end)

	_, _, err = q.Page(rows, "not a cursor", 2)
	assert.ErrorIs(t, err, cowork.ErrCursor)
}

func TestCompile_SortsByTheFactsOfAPageAndByNothingElse(t *testing.T) {
	defs := cowork.Definitions(nil)
	for _, id := range []cowork.PropertyID{cowork.SortChanged, cowork.SortSize, cowork.SortType} {
		sort := []cowork.SortKey{{Property: id, Direction: cowork.Ascending}}
		_, err := cowork.Query{Sort: sort}.Compile(defs, cowork.Context{})
		require.NoError(t, err, id)
		_, err = cowork.Query{Filter: []cowork.Condition{{Property: id, Operator: cowork.OperatorIsEmpty}}}.Compile(defs, cowork.Context{})
		assert.ErrorIs(t, err, cowork.ErrFilter, id)
		_, err = defs.Patch(nil, map[cowork.PropertyID]json.RawMessage{id: json.RawMessage(`1`)})
		assert.ErrorIs(t, err, cowork.ErrProperty, id)
		view := cowork.View{ID: "v", Name: "v", Layout: cowork.LayoutList, Query: cowork.Query{Sort: sort}}
		assert.ErrorIs(t, view.Check(defs), cowork.ErrView, id)
	}
}

func TestView_AListNeitherGroupsNorPlaces(t *testing.T) {
	defs := cowork.Definitions(nil)
	list := cowork.View{ID: "l", Name: "l", Layout: cowork.LayoutList}
	require.NoError(t, list.Check(defs))
	grouped, placed := list, list
	grouped.GroupBy = cowork.PropertyStatus
	placed.DateBy = cowork.PropertyWhen
	assert.ErrorIs(t, grouped.Check(defs), cowork.ErrView)
	assert.ErrorIs(t, placed.Check(defs), cowork.ErrView)
}

func TestPage_RowsUnderASecondApartAreEachReadOnce(t *testing.T) {
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	rows := make([]cowork.Row, 450)
	for i := range rows {
		rows[i] = cowork.Row{
			ID:       fmt.Sprintf("p%03d", i),
			Position: fmt.Sprintf("%03d", i),
			Changed:  at.Add(time.Duration(len(rows)-i) * time.Millisecond),
			Size:     int64(i % 3),
			Type:     "image/png",
		}
	}
	for _, id := range []cowork.PropertyID{cowork.SortChanged, cowork.SortSize, cowork.SortType} {
		c, err := cowork.Query{Sort: []cowork.SortKey{{Property: id, Direction: cowork.Descending}}}.
			Compile(cowork.Definitions(nil), cowork.Context{})
		require.NoError(t, err)
		sorted, seen, after := c.Apply(rows), map[string]int{}, ""
		for {
			page, next, err := c.Page(sorted, after, cowork.PageSize)
			require.NoError(t, err)
			for _, r := range page {
				seen[r.ID]++
			}
			if next == "" {
				break
			}
			after = next
		}
		require.Len(t, seen, len(rows), id)
		for row, times := range seen {
			require.Equal(t, 1, times, "%s by %s", row, id)
		}
	}
}
