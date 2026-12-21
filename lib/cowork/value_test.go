package cowork_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

var priority = cowork.Definition{
	ID: "prio", Name: "Priority", Kind: cowork.KindSelect,
	Options: []cowork.Option{
		{ID: "high", Name: "High", Color: cowork.ColorRed},
		{ID: "low", Name: "Low", Color: cowork.ColorGray},
	},
}

func TestDefinitionParse_HoldsWhatEachKindHolds(t *testing.T) {
	tests := []struct {
		name    string
		def     cowork.Definition
		holds   []string
		refuses []string
	}{
		{
			name:    "text",
			def:     cowork.Definition{Kind: cowork.KindText},
			holds:   []string{`"a note"`, `"two\nlines"`, `""`},
			refuses: []string{`3`, `"` + strings.Repeat("x", cowork.MaxTextRunes+1) + `"`, `"bell\u0007"`},
		},
		{
			name:    "number",
			def:     cowork.Definition{Kind: cowork.KindNumber},
			holds:   []string{`3`, `-2.5`, `0`},
			refuses: []string{`"3"`, `true`},
		},
		{
			name:    "checkbox",
			def:     cowork.Definition{Kind: cowork.KindCheckbox},
			holds:   []string{`true`, `false`},
			refuses: []string{`"true"`, `1`},
		},
		{
			name: "date",
			def:  cowork.Definition{Kind: cowork.KindDate},
			holds: []string{
				`{"start":"2026-12-21"}`,
				`{"start":"2026-12-21","end":"2026-12-23"}`,
				`{"start":"2026-12-21T09:00:00+09:00","end":"2026-12-21T10:00:00+09:00"}`,
			},
			refuses: []string{
				`"2026-12-21"`,
				`{"start":"21/12/2026"}`,
				`{"start":"2026-12-21","end":"2026-12-20"}`,
				`{"start":"2026-12-21","end":"2026-12-21T10:00:00Z"}`,
			},
		},
		{
			name:    "a day-only date",
			def:     cowork.Definition{Kind: cowork.KindDate, Day: true},
			holds:   []string{`{"start":"2026-12-21"}`},
			refuses: []string{`{"start":"2026-12-21T09:00:00Z"}`},
		},
		{
			name:    "person",
			def:     cowork.Definition{Kind: cowork.KindPerson},
			holds:   []string{`"grn:acme/iam/user/ana"`},
			refuses: []string{`""`, `["grn:acme/iam/user/ana"]`, `"two\nlines"`},
		},
		{
			name:  "people",
			def:   cowork.Definition{Kind: cowork.KindPeople},
			holds: []string{`["grn:acme/iam/user/ana","grn:acme/iam/bot/loa"]`},
			refuses: []string{
				`[]`,
				`["grn:acme/iam/user/ana","grn:acme/iam/user/ana"]`,
				`"grn:acme/iam/user/ana"`,
				`[` + strings.Repeat(`"p",`, cowork.MaxPeople) + `"q"]`,
			},
		},
		{
			name:    "status",
			def:     cowork.Definition{Kind: cowork.KindStatus},
			holds:   []string{`"planned"`, `"doing"`, `"waiting"`, `"review"`, `"done"`},
			refuses: []string{`"started"`, `""`},
		},
		{
			name:    "select",
			def:     priority,
			holds:   []string{`"high"`, `"low"`},
			refuses: []string{`"High"`, `"mid"`},
		},
		{
			name:    "relation",
			def:     cowork.Definition{Kind: cowork.KindRelation},
			holds:   []string{`"pg_room"`},
			refuses: []string{`""`, `7`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, raw := range tt.holds {
				v, ok := tt.def.Parse(json.RawMessage(raw))
				require.True(t, ok, raw)
				assert.Equal(t, tt.def.Kind, v.Kind(), raw)
				out, err := json.Marshal(v)
				require.NoError(t, err)
				again, ok := tt.def.Parse(out)
				require.True(t, ok, "written back as %s", out)
				assert.Equal(t, v, again, raw)
			}
			for _, raw := range tt.refuses {
				_, ok := tt.def.Parse(json.RawMessage(raw))
				assert.False(t, ok, raw)
			}
		})
	}
}

func TestDefinitionParse_NullIsNoValue(t *testing.T) {
	_, ok := cowork.Definition{Kind: cowork.KindText}.Parse(json.RawMessage(`null`))
	assert.False(t, ok)
	v, ok := cowork.Definition{Kind: cowork.KindText}.Parse(json.RawMessage(`"x"`))
	require.True(t, ok)
	assert.False(t, v.Empty())
}

func TestValueMarshalJSON_WritesADayAsADayAndATimeAsRFC3339(t *testing.T) {
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	out, err := json.Marshal(cowork.DateValue(cowork.Date{Start: day, Day: true}))
	require.NoError(t, err)
	assert.JSONEq(t, `{"start":"2026-12-21"}`, string(out))

	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.FixedZone("KST", 9*3600))
	out, err = json.Marshal(cowork.DateValue(cowork.Date{Start: at, End: at.Add(time.Hour)}))
	require.NoError(t, err)
	assert.JSONEq(t, `{"start":"2026-12-21T09:00:00+09:00","end":"2026-12-21T10:00:00+09:00"}`, string(out))

	out, err = json.Marshal(cowork.Value{})
	require.NoError(t, err)
	assert.Equal(t, "null", string(out))
}
