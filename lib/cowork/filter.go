package cowork

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Operator is how a condition compares a property with its value.
type Operator string

// The operators. Which a kind allows is its rule's in [kinds].
const (
	OperatorIs             Operator = "is"
	OperatorIsNot          Operator = "is_not"
	OperatorContains       Operator = "contains"
	OperatorDoesNotContain Operator = "does_not_contain"
	OperatorLessThan       Operator = "less_than"
	OperatorLessOrEqual    Operator = "less_or_equal"
	OperatorGreaterThan    Operator = "greater_than"
	OperatorGreaterOrEqual Operator = "greater_or_equal"
	OperatorBefore         Operator = "before"
	OperatorAfter          Operator = "after"
	OperatorOnOrBefore     Operator = "on_or_before"
	OperatorOnOrAfter      Operator = "on_or_after"
	OperatorIsEmpty        Operator = "is_empty"
	OperatorIsNotEmpty     Operator = "is_not_empty"
)

// Me is the value of a person condition that names whoever queries.
const Me = "me"

// Condition is one test of a filter: a property, an operator its kind
// allows and, for an operator that compares, a value of the kind. A
// people property is compared with one person.
type Condition struct {
	Property PropertyID      `json:"property"`
	Operator Operator        `json:"operator"`
	Value    json.RawMessage `json:"value,omitempty"`
}

// rule is what a kind decides: how its JSON is read, which operators
// test it, and how two of its values order, where they do.
type rule struct {
	parse     func(Definition, json.RawMessage) (Value, bool)
	operators []Operator
	// operand is the kind a condition's value is read as, where it is
	// not the property's own.
	operand Kind
	// compare orders two values that hold something; nil where the
	// kind does not order.
	compare func(Definition, Value, Value) int
}

var (
	equality   = []Operator{OperatorIs, OperatorIsNot, OperatorIsEmpty, OperatorIsNotEmpty}
	membership = []Operator{OperatorContains, OperatorDoesNotContain, OperatorIsEmpty, OperatorIsNotEmpty}
)

var kinds = map[Kind]rule{
	KindText: {
		parse:     parseText,
		operators: append(slices.Clone(equality), OperatorContains, OperatorDoesNotContain),
		compare: func(_ Definition, a, b Value) int {
			return strings.Compare(strings.ToLower(a.str), strings.ToLower(b.str))
		},
	},
	KindNumber: {
		parse: parseNumber,
		operators: append(slices.Clone(equality), OperatorLessThan, OperatorLessOrEqual,
			OperatorGreaterThan, OperatorGreaterOrEqual),
		compare: func(_ Definition, a, b Value) int { return compareFloat(a.num, b.num) },
	},
	KindCheckbox: {
		parse:     parseCheckbox,
		operators: []Operator{OperatorIs},
		compare:   func(_ Definition, a, b Value) int { return compareBool(a.flag, b.flag) },
	},
	KindDate: {
		parse: parseDate,
		operators: []Operator{OperatorIs, OperatorBefore, OperatorAfter, OperatorOnOrBefore,
			OperatorOnOrAfter, OperatorIsEmpty, OperatorIsNotEmpty},
		compare: func(_ Definition, a, b Value) int { return a.date.Start.Compare(b.date.Start) },
	},
	KindPerson: {
		parse:     parsePerson,
		operators: equality,
		compare:   func(_ Definition, a, b Value) int { return strings.Compare(a.str, b.str) },
	},
	KindPeople: {
		parse:     parsePeople,
		operators: membership,
		operand:   KindPerson,
	},
	KindStatus: {
		parse:     parseStatus,
		operators: equality,
		compare: func(_ Definition, a, b Value) int {
			return slices.Index(Statuses, Status(a.str)) - slices.Index(Statuses, Status(b.str))
		},
	},
	KindSelect: {
		parse:     parseSelect,
		operators: equality,
		compare:   func(d Definition, a, b Value) int { return d.option(a.str) - d.option(b.str) },
	},
	KindRelation: {
		parse:     parseRelation,
		operators: []Operator{OperatorIsEmpty, OperatorIsNotEmpty},
	},
}

func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	}
	return 1
}

// Context is who queries and where: the person "me" names, and the
// time zone a day is read in.
type Context struct {
	Me       string
	Location *time.Location
}

func (c Context) location() *time.Location {
	if c.Location == nil {
		return time.UTC
	}
	return c.Location
}

// test is a compiled condition.
type test func(Row) bool

// compile reads a condition against the properties a page's children
// have, refusing one its kind does not allow.
func (c Condition) compile(defs Defined, ctx Context) (test, error) {
	def, ok := defs[c.Property]
	if !ok {
		return nil, ErrFilter
	}
	r := kinds[def.Kind]
	if !slices.Contains(r.operators, c.Operator) {
		return nil, ErrFilter
	}
	if c.Operator == OperatorIsEmpty || c.Operator == OperatorIsNotEmpty {
		if !isNull(c.Value) {
			return nil, ErrFilter
		}
		want := c.Operator == OperatorIsEmpty
		return func(row Row) bool { return row.value(def).Empty() == want }, nil
	}
	operand, err := c.operand(def, r, ctx)
	if err != nil {
		return nil, err
	}
	switch def.Kind {
	case KindPeople:
		want := c.Operator == OperatorContains
		return func(row Row) bool {
			return slices.Contains(row.value(def).people, operand.str) == want
		}, nil
	case KindText:
		if c.Operator == OperatorContains || c.Operator == OperatorDoesNotContain {
			want := c.Operator == OperatorContains
			needle := strings.ToLower(operand.str)
			return func(row Row) bool {
				return strings.Contains(strings.ToLower(row.value(def).str), needle) == want
			}, nil
		}
	case KindCheckbox:
		return func(row Row) bool { return row.value(def).flag == operand.flag }, nil
	case KindDate:
		return dateTest(def, c.Operator, operand.date, ctx.location()), nil
	}
	return orderTest(def, r, c.Operator, operand), nil
}

// operand reads the condition's value as the kind it compares with,
// "me" being whoever queries.
func (c Condition) operand(def Definition, r rule, ctx Context) (Value, error) {
	d := def
	if r.operand != "" {
		d = Definition{ID: def.ID, Kind: r.operand}
	}
	raw := c.Value
	if d.Kind == KindPerson {
		if s, ok := parseString(raw); ok && s == Me {
			if ctx.Me == "" {
				// A view is checked before anyone queries it, so "me"
				// stands for a person that is nobody's identifier.
				return Person(Me), nil
			}
			raw, _ = json.Marshal(ctx.Me)
		}
	}
	v, ok := d.Parse(raw)
	if !ok {
		return Value{}, ErrFilter
	}
	return v, nil
}

// orderTest compares a value with the operand by the kind's order. A
// page without a value is not equal to, nor less nor greater than,
// anything.
func orderTest(def Definition, r rule, op Operator, operand Value) test {
	return func(row Row) bool {
		v := row.value(def)
		if v.Empty() {
			return op == OperatorIsNot
		}
		n := r.compare(def, v, operand)
		switch op {
		case OperatorIs:
			return n == 0
		case OperatorIsNot:
			return n != 0
		case OperatorLessThan:
			return n < 0
		case OperatorLessOrEqual:
			return n <= 0
		case OperatorGreaterThan:
			return n > 0
		}
		return n >= 0
	}
}

// dateTest compares a date by the time it covers in loc: "is" when it
// meets the operand, "before" when it starts before the operand does,
// "after" when it starts after the operand ends. A page without a
// date passes none.
func dateTest(def Definition, op Operator, operand Date, loc *time.Location) test {
	from, to := operand.span(loc)
	return func(row Row) bool {
		v := row.value(def)
		if v.Empty() {
			return false
		}
		start, end := v.date.span(loc)
		switch op {
		case OperatorIs:
			return meets(start, end, from, to)
		case OperatorBefore:
			return start.Before(from)
		case OperatorOnOrBefore:
			return start.Before(to) || start.Equal(from)
		case OperatorAfter:
			return start.After(to) || start.Equal(to) && to.After(from)
		}
		return !start.Before(from)
	}
}

// meets says whether the span from a to b shares time with the span
// from c to d, either of them possibly an instant.
func meets(a, b, c, d time.Time) bool {
	if a.Equal(b) {
		return !a.Before(c) && (a.Before(d) || c.Equal(d) && a.Equal(c))
	}
	if c.Equal(d) {
		return !c.Before(a) && c.Before(b)
	}
	return a.Before(d) && c.Before(b)
}
