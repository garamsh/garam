package cowork_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

func sheetWith(defs ...cowork.Definition) cowork.Sheet {
	s := cowork.NewSheet()
	s.Properties = defs
	return s
}

func TestSheetCheck_TakesANewSheetAndTheMockupsProperties(t *testing.T) {
	tags := cowork.Definition{ID: "tags", Name: "태그", Kind: cowork.KindSelect,
		Options: []cowork.Option{{ID: "ux", Name: "UX", Color: cowork.ColorBlue}}}
	estimate := cowork.Definition{ID: "estimate", Name: "Estimate", Kind: cowork.KindNumber}

	assert.NoError(t, cowork.NewSheet().Check(nil))
	assert.NoError(t, sheetWith(tags, estimate).Check(nil))
}

func TestSheetCheck_RefusesWhatASheetMayNotDefine(t *testing.T) {
	ok := cowork.Definition{ID: "notes", Name: "Notes", Kind: cowork.KindText}
	tests := []struct {
		name string
		def  cowork.Definition
	}{
		{"a built-in property's ID", cowork.Definition{ID: cowork.PropertyStatus, Name: "Status", Kind: cowork.KindStatus}},
		{"an ID with a space", cowork.Definition{ID: "my notes", Name: "Notes", Kind: cowork.KindText}},
		{"an empty name", cowork.Definition{ID: "notes", Name: " ", Kind: cowork.KindText}},
		{"a name too long", cowork.Definition{ID: "notes", Name: strings.Repeat("n", cowork.MaxNameRunes+1), Kind: cowork.KindText}},
		{"a relation", cowork.Definition{ID: "rel", Name: "Rel", Kind: cowork.KindRelation}},
		{"a kind no ADR made", cowork.Definition{ID: "multi", Name: "Multi", Kind: "multi_select"}},
		{"a select without options", cowork.Definition{ID: "s", Name: "S", Kind: cowork.KindSelect}},
		{"options on a text", cowork.Definition{ID: "t", Name: "T", Kind: cowork.KindText,
			Options: []cowork.Option{{ID: "a", Name: "A", Color: cowork.ColorRed}}}},
		{"an option of no colour", cowork.Definition{ID: "s", Name: "S", Kind: cowork.KindSelect,
			Options: []cowork.Option{{ID: "a", Name: "A", Color: "teal"}}}},
		{"a day on a number", cowork.Definition{ID: "n", Name: "N", Kind: cowork.KindNumber, Day: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, sheetWith(ok).Check(nil), "control")
			assert.ErrorIs(t, sheetWith(ok, tt.def).Check(nil), cowork.ErrSheet)
		})
	}
}

func TestSheetCheck_RefusesTwoPropertiesOfOneIDAndTooMany(t *testing.T) {
	notes := cowork.Definition{ID: "notes", Name: "Notes", Kind: cowork.KindText}
	assert.ErrorIs(t, sheetWith(notes, notes).Check(nil), cowork.ErrSheet)

	var many []cowork.Definition
	for i := range cowork.MaxProperties + 1 {
		many = append(many, cowork.Definition{ID: cowork.PropertyID(strings.Repeat("p", i+1)), Name: "P", Kind: cowork.KindText})
	}
	require.NoError(t, sheetWith(many[:cowork.MaxProperties]...).Check(nil), "control")
	assert.ErrorIs(t, sheetWith(many...).Check(nil), cowork.ErrSheet)
}

func TestSheetCheck_KeepsAPropertysKindAcrossAChange(t *testing.T) {
	old := sheetWith(cowork.Definition{ID: "est", Name: "Estimate", Kind: cowork.KindNumber})
	renamed := sheetWith(cowork.Definition{ID: "est", Name: "Points", Kind: cowork.KindNumber})
	retyped := sheetWith(cowork.Definition{ID: "est", Name: "Estimate", Kind: cowork.KindText})

	assert.NoError(t, renamed.Check(&old))
	assert.ErrorIs(t, retyped.Check(&old), cowork.ErrKindChanged)
}

func TestSheetCheck_RefusesAViewThatDoesNotFitTheProperties(t *testing.T) {
	notes := cowork.Definition{ID: "notes", Name: "Notes", Kind: cowork.KindText}
	tests := []struct {
		name string
		view cowork.View
	}{
		{"a board grouped by text", cowork.View{ID: "b", Name: "B", Layout: cowork.LayoutBoard, GroupBy: "notes"}},
		{"a board grouped by nothing", cowork.View{ID: "b", Name: "B", Layout: cowork.LayoutBoard}},
		{"a calendar placed by status", cowork.View{ID: "c", Name: "C", Layout: cowork.LayoutCalendar, DateBy: cowork.PropertyStatus}},
		{"a table grouped", cowork.View{ID: "t", Name: "T", Layout: cowork.LayoutTable, GroupBy: cowork.PropertyStatus}},
		{"a layout there is none of", cowork.View{ID: "g", Name: "G", Layout: "gallery"}},
		{"hiding an unknown property", cowork.View{ID: "t", Name: "T", Layout: cowork.LayoutTable, Hidden: []cowork.PropertyID{"gone"}}},
		{"a filter on an unknown property", cowork.View{ID: "t", Name: "T", Layout: cowork.LayoutTable,
			Query: cowork.Query{Filter: []cowork.Condition{{Property: "gone", Operator: cowork.OperatorIsEmpty}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := sheetWith(notes)
			require.NoError(t, s.Check(nil), "control")
			s.Views = append(s.Views, tt.view)
			assert.Error(t, s.Check(nil))
		})
	}
}

func TestDefinedPatch_SetsAndTakesAwayValuesByKind(t *testing.T) {
	sheet := sheetWith(priority)
	defs := cowork.Definitions(&sheet)
	cur := cowork.Values{cowork.PropertyStatus: cowork.StatusValue(cowork.StatusPlanned), "prio": cowork.Select("low")}

	out, err := defs.Patch(cur, map[cowork.PropertyID]json.RawMessage{
		cowork.PropertyStatus: json.RawMessage(`"doing"`),
		"prio":                json.RawMessage(`null`),
	})
	require.NoError(t, err)
	assert.Equal(t, cowork.Values{cowork.PropertyStatus: cowork.StatusValue(cowork.StatusDoing)}, out)
	assert.Equal(t, cowork.Select("low"), cur["prio"], "cur is not changed")

	for name, patch := range map[string]map[cowork.PropertyID]json.RawMessage{
		"a property the parent does not define": {"est": json.RawMessage(`3`)},
		"a value of the wrong kind":             {cowork.PropertyDue: json.RawMessage(`"tomorrow"`)},
		"the title":                             {cowork.PropertyTitle: json.RawMessage(`"Plan"`)},
	} {
		_, err := defs.Patch(cur, patch)
		assert.ErrorIs(t, err, cowork.ErrProperty, name)
	}
}

func TestDefinedFit_KeepsBuiltInsAndWhatTheNewParentDefines(t *testing.T) {
	values := cowork.Values{
		cowork.PropertyStatus: cowork.StatusValue(cowork.StatusDone),
		"prio":                cowork.Select("high"),
		"est":                 cowork.Number(3),
	}
	sheet := sheetWith(priority)

	assert.Equal(t, cowork.Values{
		cowork.PropertyStatus: cowork.StatusValue(cowork.StatusDone),
		"prio":                cowork.Select("high"),
	}, cowork.Definitions(&sheet).Fit(values))

	shrunk := priority
	shrunk.Options = shrunk.Options[1:]
	sheet = sheetWith(shrunk)
	assert.Equal(t, cowork.Values{cowork.PropertyStatus: cowork.StatusValue(cowork.StatusDone)},
		cowork.Definitions(&sheet).Fit(values), "an option that is gone")

	assert.Equal(t, cowork.Values{cowork.PropertyStatus: cowork.StatusValue(cowork.StatusDone)},
		cowork.Definitions(nil).Fit(values), "at the top")
}

func TestCheckTitle_TakesAnEmptyTitleAndRefusesTwoLines(t *testing.T) {
	assert.NoError(t, cowork.CheckTitle(""))
	assert.NoError(t, cowork.CheckTitle("주간 회의"))
	assert.ErrorIs(t, cowork.CheckTitle("a\nb"), cowork.ErrTitle)
	assert.ErrorIs(t, cowork.CheckTitle(strings.Repeat("t", cowork.MaxTitleRunes+1)), cowork.ErrTitle)
}

func TestNewID_IsNoBuiltInAndFitsASheet(t *testing.T) {
	id := cowork.PropertyID(cowork.NewID())
	assert.Len(t, string(id), 10)
	assert.NotEqual(t, id, cowork.PropertyID(cowork.NewID()))
	assert.NoError(t, sheetWith(cowork.Definition{ID: id, Name: "New", Kind: cowork.KindText}).Check(nil))
}

func TestFitKeepsATasksOwnValuesUnderAnySheet(t *testing.T) {
	held, err := cowork.Definitions(nil).Patch(nil, map[cowork.PropertyID]json.RawMessage{
		cowork.PropertyNext:        json.RawMessage(`"grn:acme:iam::user/kim"`),
		cowork.PropertyRequestedBy: json.RawMessage(`"grn:acme:iam::user/lee"`),
		cowork.PropertyOrigin:      json.RawMessage(`"page/abc"`),
	})
	require.NoError(t, err)

	for _, sheet := range []*cowork.Sheet{nil, {Properties: []cowork.Definition{{ID: "other", Name: "other", Kind: cowork.KindText}}}} {
		assert.Equal(t, held, cowork.Definitions(sheet).Fit(held))
	}
}

func TestSheetKeep_AWriteWithoutTheMarkLeavesIt(t *testing.T) {
	cur := cowork.NewFolder()
	require.True(t, cowork.NewSheet().Keep(&cur).Marked())
	off := false
	cleared := cowork.NewSheet()
	cleared.SetMark(&off)
	require.False(t, cleared.Keep(&cur).Marked())
	require.Nil(t, cowork.NewSheet().Keep(nil).Folder)
}

func TestIsFolder_OnlyAMarkedPage(t *testing.T) {
	folder, plain := cowork.NewFolder(), cowork.NewSheet()
	require.True(t, cowork.IsFolder(cowork.PageKindPage, &folder))
	require.False(t, cowork.IsFolder(cowork.PageKindFile, &folder))
	require.False(t, cowork.IsFolder(cowork.PageKindPage, &plain))
	require.False(t, cowork.IsFolder(cowork.PageKindPage, nil))
	require.NoError(t, folder.Check(nil))
}

func TestHoldsFolder_NotAFileNorWhatGaramKeeps(t *testing.T) {
	require.True(t, cowork.HoldsFolder(cowork.PageKindPage, ""))
	require.False(t, cowork.HoldsFolder(cowork.PageKindFile, ""))
	require.False(t, cowork.HoldsFolder(cowork.PageKindPage, "skills"))
}

func TestCheckFolder_RefusesMarkingWhatMayNotBeOne(t *testing.T) {
	folder, plain := cowork.NewFolder(), cowork.NewSheet()
	require.NoError(t, cowork.CheckFolder(cowork.PageKindPage, "", false, true, folder, &plain))
	require.ErrorIs(t, cowork.CheckFolder(cowork.PageKindPage, "", false, false, folder, &plain), cowork.ErrFolder)
	require.ErrorIs(t, cowork.CheckFolder(cowork.PageKindFile, "", false, true, folder, nil), cowork.ErrFolder)
	require.ErrorIs(t, cowork.CheckFolder(cowork.PageKindPage, ".memory", false, true, folder, nil), cowork.ErrFolder)
	require.NoError(t, cowork.CheckFolder(cowork.PageKindPage, "", false, false, folder, &folder),
		"a folder moved under a page keeps its mark")
	require.NoError(t, cowork.CheckFolder(cowork.PageKindFile, "", false, false, plain, nil))
}

func TestCheckFolder_RefusesMarkingAToDoOrASchedule(t *testing.T) {
	folder, plain := cowork.NewFolder(), cowork.NewSheet()
	for _, id := range []cowork.PropertyID{
		cowork.PropertyAssignee, cowork.PropertyStatus, cowork.PropertyAccountable, cowork.PropertyWhen,
	} {
		tasked := cowork.Tasked(cowork.Values{id: cowork.Text("x")})
		require.True(t, tasked, id)
		require.ErrorIs(t, cowork.CheckFolder(cowork.PageKindPage, "", tasked, true, folder, &plain), cowork.ErrFolder, id)
		require.NoError(t, cowork.CheckFolder(cowork.PageKindPage, "", tasked, true, folder, &folder), id)
	}
	require.False(t, cowork.Tasked(cowork.Values{cowork.PropertyNext: cowork.Text("x")}))
}

func TestSheetAddList_AStandingPageMadeAFolderGetsAListFirst(t *testing.T) {
	marked := true
	plain := cowork.NewSheet()
	made := cowork.NewSheet()
	made.SetMark(&marked)

	got := made.AddList(&plain)
	require.Equal(t, cowork.LayoutList, got.Views[0].Layout)
	require.Len(t, got.Views, len(plain.Views)+1)
	require.NoError(t, got.Check(&plain))
	require.Equal(t, cowork.LayoutTable, made.Views[0].Layout, "the sheet written is not changed")
	require.Equal(t, got, made.AddList(nil), "a page without a sheet gets one too")

	require.Equal(t, plain, plain.AddList(nil))
	require.Equal(t, made, made.AddList(&got), "a list removed from a folder stays removed")
}

func TestSheetAddList_KeepsAListAndTakesAFreeID(t *testing.T) {
	marked := true
	sheet := cowork.Sheet{Folder: &marked, Views: []cowork.View{{ID: "mine", Name: "mine", Layout: cowork.LayoutList}}}
	require.Equal(t, sheet, sheet.AddList(nil))

	sheet.Views = []cowork.View{{ID: "list", Name: "list", Layout: cowork.LayoutTable}}
	got := sheet.AddList(nil)
	require.Equal(t, "list2", got.Views[0].ID)
	require.NoError(t, got.Check(nil))
}

func TestPageDefinitions_APageHasItsOwnBesideItsParents(t *testing.T) {
	parent := &cowork.Sheet{Properties: []cowork.Definition{{ID: "a", Name: "Theirs", Kind: cowork.KindText}}}
	own := &cowork.Sheet{
		Properties: []cowork.Definition{{ID: "c", Name: "For children", Kind: cowork.KindText}},
		Own: []cowork.Definition{
			{ID: "a", Name: "Mine", Kind: cowork.KindNumber},
			{ID: "b", Name: "Mine too", Kind: cowork.KindText},
		},
	}
	got := cowork.PageDefinitions(parent, own)

	assert.Equal(t, "Theirs", got["a"].Name)
	assert.Equal(t, "Mine too", got["b"].Name)
	assert.NotContains(t, got, cowork.PropertyID("c"), "the page has what it gives its children")
	assert.NotContains(t, cowork.Definitions(own), cowork.PropertyID("b"), "a child has what the page keeps")
}

func TestSheet_Keep_OwnPropertiesStayUnlessSaid(t *testing.T) {
	cur := &cowork.Sheet{Own: []cowork.Definition{{ID: "b", Name: "Mine", Kind: cowork.KindText}}}
	var silent, emptied, again cowork.Sheet
	require.NoError(t, json.Unmarshal([]byte(`{"properties":[],"views":[]}`), &silent))
	require.NoError(t, json.Unmarshal([]byte(`{"properties":[],"views":[],"ownProperties":[]}`), &emptied))

	assert.Len(t, silent.Keep(cur).Own, 1, "a write that says nothing of it keeps it")
	assert.Empty(t, emptied.Keep(cur).Own)
	out, err := json.Marshal(emptied)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(out, &again))
	assert.NotNil(t, again.Own, "an empty list does not survive encoding: %s", out)
}

func TestSheet_Check_OwnPropertiesHoldTheCollectionsRules(t *testing.T) {
	text := cowork.Definition{ID: "b", Name: "Mine", Kind: cowork.KindText}
	many := make([]cowork.Definition, cowork.MaxProperties+1)
	for i := range many {
		many[i] = cowork.Definition{ID: cowork.PropertyID("p" + strconv.Itoa(i)), Name: "n", Kind: cowork.KindText}
	}
	for _, tc := range []struct {
		name string
		next []cowork.Definition
		want error
	}{
		{"too many", many, cowork.ErrSheet},
		{"twice", []cowork.Definition{text, text}, cowork.ErrSheet},
		{"a built-in", []cowork.Definition{{ID: cowork.PropertyStatus, Name: "s", Kind: cowork.KindText}}, cowork.ErrSheet},
		{"another kind", []cowork.Definition{{ID: "b", Name: "Mine", Kind: cowork.KindNumber}}, cowork.ErrKindChanged},
		{"as it was", []cowork.Definition{text}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := cowork.Sheet{Own: tc.next}.Check(&cowork.Sheet{Own: []cowork.Definition{text}})
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestWithoutRemoved_DropsTheValuesOfThePagesOwnDefinitionsTakenAway(t *testing.T) {
	text := func(id cowork.PropertyID) cowork.Definition {
		return cowork.Definition{ID: id, Name: string(id), Kind: cowork.KindText}
	}
	old := cowork.NewSheet()
	old.Own = []cowork.Definition{text("kept"), text("gone"), text("given")}
	next := cowork.NewSheet()
	next.Own = []cowork.Definition{text("kept")}
	parent := cowork.NewSheet()
	parent.Properties = []cowork.Definition{text("given")}
	values := map[cowork.PropertyID]json.RawMessage{
		"kept": []byte(`"a"`), "gone": []byte(`"b"`), "given": []byte(`"c"`), "other": []byte(`"d"`),
	}

	got := cowork.WithoutRemoved(values, &parent, &old, &next)

	assert.Equal(t, map[cowork.PropertyID]json.RawMessage{
		"kept": []byte(`"a"`), "given": []byte(`"c"`), "other": []byte(`"d"`),
	}, got)
	assert.Len(t, values, 4, "what it was given stays as it was")
}

func TestMadeForOwn(t *testing.T) {
	own := cowork.NewSheet()
	own.Own = []cowork.Definition{{ID: "a", Name: "A", Kind: cowork.KindText}}
	// As a screen sends a new sheet back: empty lists for none.
	sentBack := own
	sentBack.Views = slices.Clone(own.Views)
	for i := range sentBack.Views {
		sentBack.Views[i].Filter, sentBack.Views[i].Sort = []cowork.Condition{}, []cowork.SortKey{}
	}
	gives := own
	gives.Properties = []cowork.Definition{{ID: "b", Name: "B", Kind: cowork.KindText}}
	empty := cowork.NewSheet()
	folder := cowork.NewFolder()
	folder.Own = own.Own

	assert.True(t, cowork.MadeForOwn(false, nil, own), "a first sheet of its own properties")
	assert.True(t, cowork.MadeForOwn(false, nil, sentBack))
	assert.True(t, cowork.MadeForOwn(true, &own, empty), "with the property gone again")
	assert.False(t, cowork.MadeForOwn(false, &empty, own), "a sheet the page already had")
	viewed := empty
	viewed.Views = []cowork.View{{ID: "list", Name: "list", Layout: cowork.LayoutList}}
	assert.True(t, cowork.MadeForOwn(false, nil, viewed), "a first sheet of views alone")
	off := false
	was, unmarked := cowork.NewFolder(), cowork.NewFolder()
	unmarked.SetMark(&off)
	assert.True(t, cowork.MadeForOwn(false, &was, unmarked), "a folder turned back to a page")
	unmarked.Properties = gives.Properties
	assert.False(t, cowork.MadeForOwn(false, &was, unmarked), "one turned back that gives a field")
	assert.False(t, cowork.MadeForOwn(true, &own, gives), "one that now gives a field")
	assert.False(t, cowork.MadeForOwn(true, &own, folder), "one now marked")
}

// A sheet is stored and sent with the mark under both its names, and one
// that has either alone says the same (ADR-0439).
func TestSheetMark_IsReadUnderEitherNameAndWrittenUnderBoth(t *testing.T) {
	for stored, want := range map[string]bool{
		`{"drawer":true}`:                true,
		`{"folder":true}`:                true,
		`{"folder":true,"drawer":false}`: true,
		`{"folder":false,"drawer":true}`: false,
	} {
		var s cowork.Sheet
		require.NoError(t, json.Unmarshal([]byte(stored), &s), stored)
		require.Equal(t, want, s.Marked(), stored)
		b, err := json.Marshal(s)
		require.NoError(t, err)
		require.Contains(t, string(b), fmt.Sprintf(`"folder":%t,"drawer":%t`, want, want), stored)
	}
	var none cowork.Sheet
	require.NoError(t, json.Unmarshal([]byte(`{}`), &none))
	b, err := json.Marshal(none)
	require.NoError(t, err)
	require.NotContains(t, string(b), "folder")
	require.NotContains(t, string(b), "drawer")
}

// A writer from before ADR-0439 reads `drawer` and drops `folder`; what
// it writes, with the mark or without, leaves the page a folder.
func TestSheetMark_SurvivesAWriterThatKnowsTheOldNameAlone(t *testing.T) {
	type before struct {
		Properties []cowork.Definition `json:"properties"`
		Views      []cowork.View       `json:"views"`
		Drawer     *bool               `json:"drawer,omitempty"`
	}
	cur := cowork.NewFolder()
	b, err := json.Marshal(cur)
	require.NoError(t, err)
	var old before
	require.NoError(t, json.Unmarshal(b, &old))
	require.NotNil(t, old.Drawer)
	require.True(t, *old.Drawer, "a reader from before sees the mark")

	for name, write := range map[string]before{"written back": old, "written without it": {Views: old.Views}} {
		b, err := json.Marshal(write)
		require.NoError(t, err)
		var next cowork.Sheet
		require.NoError(t, json.Unmarshal(b, &next))
		require.True(t, next.Keep(&cur).Marked(), name)
	}
}

func TestMark_RefusesTwoNamesThatDiffer(t *testing.T) {
	on, off := true, false
	for _, c := range []struct{ folder, drawer, want *bool }{
		{&on, nil, &on}, {nil, &on, &on}, {&off, &off, &off}, {nil, nil, nil},
	} {
		got, err := cowork.Mark(c.folder, c.drawer)
		require.NoError(t, err)
		require.Equal(t, c.want, got)
	}
	_, err := cowork.Mark(&on, &off)
	require.ErrorIs(t, err, cowork.ErrFolder)
	require.ErrorIs(t, cowork.UnderOldName(err), cowork.ErrDrawer)
	require.ErrorIs(t, cowork.UnderOldName(cowork.ErrSheet), cowork.ErrSheet)
}

func TestSheet_KeepNeitherSetsNorClearsTheTemplateMark(t *testing.T) {
	template := cowork.NewSheet()
	template.AsTemplate = true
	var fromAnOlderApp cowork.Sheet
	require.NoError(t, json.Unmarshal([]byte(`{"properties":[],"views":[]}`), &fromAnOlderApp))

	assert.True(t, fromAnOlderApp.Keep(&template).AsTemplate, "a write without the mark")

	ordinary := cowork.NewSheet()
	marked := cowork.NewSheet()
	marked.AsTemplate = true
	assert.False(t, marked.Keep(&ordinary).AsTemplate, "a write over an ordinary page")
	assert.False(t, marked.Keep(nil).AsTemplate, "a write over a page without a sheet")
}
