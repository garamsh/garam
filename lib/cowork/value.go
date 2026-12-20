package cowork

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"time"
	"unicode/utf8"
)

// Value is what a page holds for one property, of the property's kind.
// Its zero value holds nothing; a page without a value for a property
// keeps none rather than a zero one.
type Value struct {
	kind   Kind
	str    string
	num    float64
	flag   bool
	date   Date
	people []string
}

// Date is a date value: a day or a time, and an end not before it.
type Date struct {
	// Start is the day, at midnight UTC, or the time.
	Start time.Time
	// End is the last day or the end time; zero where there is none.
	End time.Time
	// Day says Start and End are days.
	Day bool
}

// Values are a page's values by property ID.
type Values map[PropertyID]Value

// Text is a text value.
func Text(s string) Value { return Value{kind: KindText, str: s} }

// Number is a number value.
func Number(n float64) Value { return Value{kind: KindNumber, num: n} }

// Checkbox is a checkbox value.
func Checkbox(b bool) Value { return Value{kind: KindCheckbox, flag: b} }

// DateValue is a date value.
func DateValue(d Date) Value { return Value{kind: KindDate, date: d} }

// Person is a person value.
func Person(id string) Value { return Value{kind: KindPerson, str: id} }

// People is a people value.
func People(ids ...string) Value { return Value{kind: KindPeople, people: ids} }

// StatusValue is a status value.
func StatusValue(s Status) Value { return Value{kind: KindStatus, str: string(s)} }

// Select is a select value, by option ID.
func Select(option string) Value { return Value{kind: KindSelect, str: option} }

// Relation is a relation value, by page ID.
func Relation(page string) Value { return Value{kind: KindRelation, str: page} }

// Kind is the kind of the value, empty for none.
func (v Value) Kind() Kind { return v.kind }

// Empty says the value holds nothing.
func (v Value) Empty() bool { return v.kind == "" }

// String is a text, person, status, select or relation value.
func (v Value) String() string { return v.str }

// Number is a number value.
func (v Value) Number() float64 { return v.num }

// Checkbox is a checkbox value.
func (v Value) Checkbox() bool { return v.flag }

// Date is a date value.
func (v Value) Date() Date { return v.date }

// People is a people value.
func (v Value) People() []string { return slices.Clone(v.people) }

type dateJSON struct {
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
}

// MarshalJSON writes the value as the API carries it: a string for
// text, a person, a status, a select's option ID and a relation's page
// ID, a number, a boolean, a list of people, and a date as its start
// and end, each `YYYY-MM-DD` for a day and RFC 3339 for a time. A
// value that holds nothing is null.
func (v Value) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case "":
		return []byte("null"), nil
	case KindNumber:
		return json.Marshal(v.num)
	case KindCheckbox:
		return json.Marshal(v.flag)
	case KindPeople:
		return json.Marshal(v.people)
	case KindDate:
		d := dateJSON{Start: v.date.format(v.date.Start)}
		if !v.date.End.IsZero() {
			d.End = v.date.format(v.date.End)
		}
		return json.Marshal(d)
	}
	return json.Marshal(v.str)
}

func (d Date) format(t time.Time) string {
	if d.Day {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.RFC3339)
}

// Parse reads a value of the definition's kind from JSON, and false
// where the JSON is not one: null is none, and a property without a
// value is absent rather than null.
func (d Definition) Parse(raw json.RawMessage) (Value, bool) {
	rule, ok := kinds[d.Kind]
	if !ok || isNull(raw) {
		return Value{}, false
	}
	return rule.parse(d, raw)
}

func isNull(raw json.RawMessage) bool {
	return len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

func parseString(raw json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func parseText(_ Definition, raw json.RawMessage) (Value, bool) {
	s, ok := parseString(raw)
	if !ok || utf8.RuneCountInString(s) > MaxTextRunes || !text(s) {
		return Value{}, false
	}
	return Text(s), true
}

func parseNumber(_ Definition, raw json.RawMessage) (Value, bool) {
	var n float64
	if err := json.Unmarshal(raw, &n); err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return Value{}, false
	}
	return Number(n), true
}

func parseCheckbox(_ Definition, raw json.RawMessage) (Value, bool) {
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return Value{}, false
	}
	return Checkbox(b), true
}

func person(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= MaxPersonRunes && line(s)
}

func parsePerson(_ Definition, raw json.RawMessage) (Value, bool) {
	s, ok := parseString(raw)
	if !ok || !person(s) {
		return Value{}, false
	}
	return Person(s), true
}

func parsePeople(_ Definition, raw json.RawMessage) (Value, bool) {
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil || len(ids) == 0 || len(ids) > MaxPeople {
		return Value{}, false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !person(id) || seen[id] {
			return Value{}, false
		}
		seen[id] = true
	}
	return People(ids...), true
}

func parseStatus(_ Definition, raw json.RawMessage) (Value, bool) {
	s, ok := parseString(raw)
	if !ok || !slices.Contains(Statuses, Status(s)) {
		return Value{}, false
	}
	return StatusValue(Status(s)), true
}

func parseSelect(d Definition, raw json.RawMessage) (Value, bool) {
	s, ok := parseString(raw)
	if !ok || d.option(s) < 0 {
		return Value{}, false
	}
	return Select(s), true
}

func parseRelation(_ Definition, raw json.RawMessage) (Value, bool) {
	s, ok := parseString(raw)
	if !ok || s == "" || utf8.RuneCountInString(s) > MaxPageIDRunes || !line(s) {
		return Value{}, false
	}
	return Relation(s), true
}

func parseDate(d Definition, raw json.RawMessage) (Value, bool) {
	var j dateJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		return Value{}, false
	}
	start, day, ok := parseInstant(j.Start)
	if !ok || d.Day && !day {
		return Value{}, false
	}
	out := Date{Start: start, Day: day}
	if j.End != "" {
		end, endDay, ok := parseInstant(j.End)
		if !ok || endDay != day || end.Before(start) {
			return Value{}, false
		}
		out.End = end
	}
	return DateValue(out), true
}

// parseInstant reads a day, `YYYY-MM-DD`, or an RFC 3339 time.
func parseInstant(s string) (time.Time, bool, bool) {
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true, true
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, false, err == nil
}

// span is the time a date covers in loc: a day from its midnight to
// the next, a time from its start to its end, or at its start alone.
func (d Date) span(loc *time.Location) (from, to time.Time) {
	if !d.Day {
		if d.End.IsZero() {
			return d.Start, d.Start
		}
		return d.Start, d.End
	}
	last := d.End
	if last.IsZero() {
		last = d.Start
	}
	return midnight(d.Start, loc), midnight(last, loc).AddDate(0, 0, 1)
}

func midnight(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
}
