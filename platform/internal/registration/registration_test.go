package registration_test

import (
	"strings"
	"testing"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/registration"
)

func TestValidateEntries(t *testing.T) {
	rep := registration.Entry{LocalID: "a", Name: "Assistant", Kind: registration.KindRepresentative}
	reg := registration.Entry{LocalID: "b", Name: "Reviewer", Kind: registration.KindRegistered}
	many := make([]registration.Entry, registration.MaxBots+1)
	for i := range many {
		many[i] = registration.Entry{LocalID: strings.Repeat("x", i+1), Name: "n", Kind: registration.KindRegistered}
	}
	tests := []struct {
		name    string
		entries []registration.Entry
		ok      bool
	}{
		{"representative alone", []registration.Entry{rep}, true},
		{"representative and registered", []registration.Entry{rep, reg}, true},
		{"none", nil, false},
		{"no representative", []registration.Entry{reg}, false},
		{"two representatives", []registration.Entry{rep, {LocalID: "c", Name: "n", Kind: registration.KindRepresentative}}, false},
		{"an id twice", []registration.Entry{rep, {LocalID: "a", Name: "n", Kind: registration.KindRegistered}}, false},
		{"a blank name", []registration.Entry{{LocalID: "a", Name: " ", Kind: registration.KindRepresentative}}, false},
		{"an unknown kind", []registration.Entry{rep, {LocalID: "z", Name: "n", Kind: "published"}}, false},
		{"too many", many, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := registration.ValidateEntries(tc.entries)
			if tc.ok != (err == nil) {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
			if err != nil && !errorx.IsKind(err, errorx.KindInvalidArgument) {
				t.Fatalf("kind = %v, want invalid argument", err)
			}
		})
	}
}

func TestValidateBody(t *testing.T) {
	for body, ok := range map[string]bool{"hi": true, "": false, "  \n": false, strings.Repeat("a", registration.MaxBody): true, strings.Repeat("a", registration.MaxBody+1): false} {
		if err := registration.ValidateBody(body); ok != (err == nil) {
			t.Errorf("ValidateBody(len %d) = %v, want ok=%v", len(body), err, ok)
		}
	}
}

func TestNewBotGRNIsABotOfTheOrganization(t *testing.T) {
	g := registration.NewBotGRN(grn.Org("acme"), "reg-1")
	if g.String() != "grn:acme/iam/bot/reg-1" {
		t.Fatalf("grn = %s", g)
	}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
}
