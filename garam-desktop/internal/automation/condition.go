package automation

import (
	"encoding/json"
	"slices"
	"strings"
)

// The scopes of a condition: messages from inside the organization
// alone, or from anyone the message server can tell, inside it or not.
const (
	ScopeOrg    = "org"
	ScopeAnyone = "anyone"
)

// Condition is what a message has to meet to wake an automation: from
// within Scope, from one of Senders where it names any, and holding
// every word of Contains, in any case, where it names any.
type Condition struct {
	Scope    string   `json:"scope"`
	Senders  []string `json:"senders"`
	Contains []string `json:"contains"`
}

// normalized answers c with its scope set, ScopeOrg for none, and its
// lists without blanks, or ErrWhen.
func (c Condition) normalized() (Condition, error) {
	switch c.Scope {
	case "":
		c.Scope = ScopeOrg
	case ScopeOrg, ScopeAnyone:
	default:
		return Condition{}, ErrWhen
	}
	c.Senders, c.Contains = words(c.Senders), words(c.Contains)
	return c, nil
}

// words answers list trimmed, without blanks, nil for none.
func words(list []string) []string {
	var out []string
	for _, w := range list {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// Wakes says whether e wakes an automation of c. A schedule's signal
// wakes it whatever c says, since it is the automation's own. A
// message's wakes where it meets c; a sender the message server cannot tell
// never does. A signal of any other type does not.
func (c Condition) Wakes(e Event) bool {
	switch e.Type {
	case TypeSchedule:
		return true
	case TypeMessage:
	default:
		return false
	}
	var m MessageData
	if err := json.Unmarshal(e.Data, &m); err != nil {
		return false
	}
	switch {
	case m.Standing == StandingInOrg:
	case m.Standing == StandingOutOfOrg && c.Scope == ScopeAnyone:
	default:
		return false
	}
	if len(c.Senders) > 0 && !slices.Contains(c.Senders, m.Sender) {
		return false
	}
	body := strings.ToLower(m.Body)
	for _, w := range c.Contains {
		if !strings.Contains(body, strings.ToLower(w)) {
			return false
		}
	}
	return true
}
