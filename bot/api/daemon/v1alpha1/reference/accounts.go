package reference

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// AccountHarness is the one harness the reference place keeps engine accounts for (ACCT-1).
const AccountHarness = "codex"

// defaultAccount is the account every engine has, the engine's own login, which stays (ACCT-4).
const defaultAccount = "default"

// seedAccounts gives the reference place the default account and one more of AccountHarness, which
// needs a sign-in, in that order.
func seedAccounts() []v1alpha1.Account {
	used, resets := 42.0, time.Date(2126, 12, 23, 9, 0, 0, 0, time.UTC)
	return []v1alpha1.Account{
		{ID: defaultAccount, Label: "Owner", Kind: "subscription", State: "ready", InUse: true, Usage: []v1alpha1.AccountUsage{
			{Window: v1alpha1.UsageFiveHour, Percent: &used, ResetsAt: &resets, AsOf: resets.AddDate(-100, 0, 0)},
		}},
		{ID: "second", Label: "Second", Kind: "subscription", State: "expired", SignIn: v1alpha1.SignInNeeded},
	}
}

// accountsLocked is the accounts of the request's harness, or false after answering 404 (ACCT-1).
func (s *Server) accountsLocked(w http.ResponseWriter, r *http.Request) bool {
	if r.PathValue("harness") != AccountHarness {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place keeps no accounts for this harness")
		return false
	}
	return true
}

func (s *Server) answerAccounts(w http.ResponseWriter) {
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.Account]{Items: slices.Clone(s.accounts)})
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accountsLocked(w, r) {
		s.answerAccounts(w)
	}
}

// listLoginChanges answers the changes that led to seedAccounts: another account's login was put in the
// place of the second's (ACCT-7).
func (s *Server) listLoginChanges(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.accountsLocked(w, r) {
		return
	}
	signedIn := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	answer(w, http.StatusOK, v1alpha1.List[v1alpha1.LoginChange]{Items: []v1alpha1.LoginChange{
		{Account: "second", Change: v1alpha1.LoginChangeSignedIn, At: signedIn},
		{Account: "second", Change: v1alpha1.LoginChangeReplaced, At: signedIn.Add(time.Hour), Since: &signedIn, Bots: []string{"ada", "kai"}},
	}})
}

// listLeftRecords answers one folder that records stayed in (ACCT-8).
func (s *Server) listLeftRecords(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accountsLocked(w, r) {
		answer(w, http.StatusOK, v1alpha1.List[v1alpha1.LeftRecords]{Items: []v1alpha1.LeftRecords{{Folder: "/home/owner/.codex", Unknown: 3}}})
	}
}

// putAccountOrder sets the order, which names every account once (ACCT-2).
func (s *Server) putAccountOrder(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.accountsLocked(w, r) {
		return
	}
	var body v1alpha1.AccountOrder
	if err := decode(r, &body); err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the body is not an order")
		return
	}
	held := make([]string, 0, len(s.accounts))
	for _, a := range s.accounts {
		held = append(held, a.ID)
	}
	sorted := slices.Sorted(slices.Values(body.Order))
	if !slices.Equal(sorted, slices.Sorted(slices.Values(held))) || len(slices.Compact(sorted)) != len(sorted) {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the order names each account once")
		return
	}
	byID := map[string]v1alpha1.Account{}
	for _, a := range s.accounts {
		byID[a.ID] = a
	}
	ordered := make([]v1alpha1.Account, 0, len(body.Order))
	for _, id := range body.Order {
		ordered = append(ordered, byID[id])
	}
	s.accounts = ordered
	s.changed(v1alpha1.ChangeLogin, AccountHarness)
	s.answerAccounts(w)
}

// putAccountInUse has one account be in use (ACCT-10).
func (s *Server) putAccountInUse(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.accountsLocked(w, r) {
		return
	}
	var body v1alpha1.AccountInUse
	if err := decode(r, &body); err != nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the body names no account")
		return
	}
	i := slices.IndexFunc(s.accounts, func(a v1alpha1.Account) bool { return a.ID == body.Account })
	if i < 0 {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place holds no such account")
		return
	}
	if s.accounts[i].State == "expired" {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the account needs a sign-in first")
		return
	}
	for j := range s.accounts {
		s.accounts[j].InUse = i == j
	}
	s.changed(v1alpha1.ChangeLogin, AccountHarness)
	s.answerAccounts(w)
}

func (s *Server) getAccountSwitching(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(w, http.StatusOK, s.switching)
}

// putAccountSwitching sets whether a Bot goes on with another account at a limit (ACCT-11).
func (s *Server) putAccountSwitching(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var body v1alpha1.AccountSwitchingWrite
	if err := decode(r, &body); err != nil || body.Auto == nil && body.Claude == nil && body.Codex == nil {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the body says not whether")
		return
	}
	claude, codex := body.Claude, body.Codex
	if body.Auto != nil {
		claude, codex = body.Auto, body.Auto
	}
	if claude != nil && (!body.IfUnset || s.switching.Claude == v1alpha1.ClaudeUnset) {
		s.switching.Claude = v1alpha1.ClaudeOff
		if *claude {
			s.switching.Claude = v1alpha1.ClaudeOn
		}
	}
	if codex != nil {
		s.switching.Codex = *codex
	}
	s.switching.Auto = s.switching.Claude == v1alpha1.ClaudeOn && s.switching.Codex
	answer(w, http.StatusOK, s.switching)
}

// putAccountLabel renames an account (ACCT-3).
func (s *Server) putAccountLabel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.accountsLocked(w, r) {
		return
	}
	var body v1alpha1.AccountLabel
	if err := decode(r, &body); err != nil || body.Label == "" || len(body.Label) > 128 || strings.ContainsAny(body.Label, "\r\n\x00") {
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "a label is one line of at most 128 characters")
		return
	}
	i := slices.IndexFunc(s.accounts, func(a v1alpha1.Account) bool { return a.ID == r.PathValue("id") })
	if i < 0 {
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place holds no such account")
		return
	}
	s.accounts[i].Label = body.Label
	s.changed(v1alpha1.ChangeLogin, AccountHarness)
	s.answerAccounts(w)
}

// deleteAccount removes an account, and refuses the default one (ACCT-4).
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.accountsLocked(w, r) {
		return
	}
	id := r.PathValue("id")
	i := slices.IndexFunc(s.accounts, func(a v1alpha1.Account) bool { return a.ID == id })
	switch {
	case i < 0:
		fail(w, http.StatusNotFound, v1alpha1.ErrNotFound, "the place holds no such account")
	case id == defaultAccount:
		fail(w, http.StatusBadRequest, v1alpha1.ErrInvalidRequest, "the engine's own login stays")
	default:
		s.accounts = slices.Delete(s.accounts, i, i+1)
		s.changed(v1alpha1.ChangeLogin, AccountHarness)
		w.WriteHeader(http.StatusNoContent)
	}
}
