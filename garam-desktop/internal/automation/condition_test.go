package automation_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

func mail(sender, body string) message.Mail {
	return message.Mail{Message: message.Message{
		ID: "m1", Kind: message.KindMail, Sender: sender, Recipient: "mira", Body: body,
		SentAt: time.Date(2026, time.December, 15, 9, 0, 0, 0, time.UTC),
	}}
}

// Every signal carries the attributes CloudEvents requires, and the
// time, subject and data it has.
func TestEventsCarryTheRequiredAttributes(t *testing.T) {
	r := automation.Resource{ID: "A1", Spec: automation.Spec{Bot: "mira"}}
	due := time.Date(2026, time.December, 15, 9, 0, 0, 0, time.UTC)
	for name, e := range map[string]automation.Event{
		"schedule": automation.ScheduleEvent(r, due),
		"message":  automation.MessageEvent(mail("noor", "hi"), automation.StandingInOrg),
	} {
		t.Run(name, func(t *testing.T) {
			if e.ID == "" || e.Source == "" || e.SpecVersion != "1.0" || e.Type == "" {
				t.Fatalf("an attribute CloudEvents requires is missing: %+v", e)
			}
			if e.Time.IsZero() || e.Subject == "" || e.DataContentType != "application/json" || len(e.Data) == 0 {
				t.Fatalf("an attribute the signal has is missing: %+v", e)
			}
		})
	}
	if e := automation.MessageEvent(mail("noor", "hi"), automation.StandingInOrg); e.Subject != "noor" ||
		e.Type != automation.TypeMessage {
		t.Fatalf("a message's signal is %+v, want its sender as the subject", e)
	}
}

func TestConditionWakes(t *testing.T) {
	org := automation.Condition{Scope: automation.ScopeOrg}
	anyone := automation.Condition{Scope: automation.ScopeAnyone}
	for name, test := range map[string]struct {
		when  automation.Condition
		event automation.Event
		wakes bool
	}{
		"a message from inside the organization": {
			org, automation.MessageEvent(mail("noor", "hi"), automation.StandingInOrg), true,
		},
		"a message from outside the organization": {
			org, automation.MessageEvent(mail("noor", "hi"), automation.StandingOutOfOrg), false,
		},
		"a message from outside, to anyone": {
			anyone, automation.MessageEvent(mail("noor", "hi"), automation.StandingOutOfOrg), true,
		},
		"a sender nobody can tell": {
			anyone, automation.MessageEvent(mail("noor", "hi"), automation.StandingUnknown), false,
		},
		"a message with no mark": {
			anyone, automation.MessageEvent(mail("noor", "hi"), ""), false,
		},
		"a sender it names": {
			automation.Condition{Scope: automation.ScopeOrg, Senders: []string{"noor"}},
			automation.MessageEvent(mail("noor", "hi"), automation.StandingInOrg), true,
		},
		"a sender it does not name": {
			automation.Condition{Scope: automation.ScopeOrg, Senders: []string{"noor"}},
			automation.MessageEvent(mail("ada", "hi"), automation.StandingInOrg), false,
		},
		"every word, in any case": {
			automation.Condition{Scope: automation.ScopeOrg, Contains: []string{"invoice", "due"}},
			automation.MessageEvent(mail("noor", "The Invoice is DUE."), automation.StandingInOrg), true,
		},
		"a word missing": {
			automation.Condition{Scope: automation.ScopeOrg, Contains: []string{"invoice", "due"}},
			automation.MessageEvent(mail("noor", "The invoice is paid."), automation.StandingInOrg), false,
		},
		"a schedule, whatever the condition": {
			automation.Condition{Scope: automation.ScopeOrg, Senders: []string{"noor"}, Contains: []string{"x"}},
			automation.ScheduleEvent(automation.Resource{ID: "A1"}, time.Now()), true,
		},
		"a signal of another type": {
			anyone, automation.Event{ID: "w1", Source: "hook", SpecVersion: "1.0", Type: "com.example.push"}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := test.when.Wakes(test.event); got != test.wakes {
				t.Fatalf("Wakes answered %v, want %v", got, test.wakes)
			}
		})
	}
}

func TestAllowPermits(t *testing.T) {
	for name, test := range map[string]struct {
		allow automation.Allow
		tool  string
		want  bool
	}{
		"an empty list":       {automation.Allow{}, "list_inbox", false},
		"a tool it names":     {automation.Allow{Tools: []string{"list_inbox"}}, "list_inbox", true},
		"a tool it does not":  {automation.Allow{Tools: []string{"list_inbox"}}, "send_chat", false},
		"an output's tool":    {automation.Allow{Outputs: []string{"chat"}}, "send_chat", true},
		"another output's":    {automation.Allow{Outputs: []string{"chat"}}, "send_mail", false},
		"every tool":          {automation.Allow{All: true}, "notes__echo", true},
		"a connector's named": {automation.Allow{Tools: []string{"notes__echo"}}, "notes__echo", true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := test.allow.Permits(test.tool); got != test.want {
				t.Fatalf("Permits(%s) answered %v, want %v", test.tool, got, test.want)
			}
		})
	}
}

func TestAllowPermitsConnector(t *testing.T) {
	assert.True(t, automation.Allow{All: true}.PermitsConnector("gh"))
	assert.True(t, automation.Allow{Tools: []string{"gh__search"}}.PermitsConnector("gh"))
	assert.False(t, automation.Allow{Tools: []string{"make_wait", "ghe__search"}}.PermitsConnector("gh"))
}

// A write of GitHub goes by the names alone.
func TestAllowNames(t *testing.T) {
	for name, allow := range map[string]struct {
		allow automation.Allow
		want  bool
	}{
		"named":    {allow: automation.Allow{Tools: []string{"push_branch"}}, want: true},
		"all":      {allow: automation.Allow{All: true}},
		"not that": {allow: automation.Allow{Tools: []string{"write_issue"}}},
	} {
		if got := allow.allow.Names("push_branch"); got != allow.want {
			t.Errorf("%s: Names answered %v, want %v", name, got, allow.want)
		}
	}
}
