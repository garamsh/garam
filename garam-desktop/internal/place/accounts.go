package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// accountsSince is the release that added engine accounts (ACCT-1 to
// ACCT-4).
const accountsSince = "0.10.0"

// loginValuesSince is the release that added the Bots that wait for a
// sign-in (ACCT-6) and the folders records stayed in (ACCT-8).
const loginValuesSince = "0.28.0"

// accountInUseSince is the release that added the account in use and
// going on with another at a limit (ACCT-10, ACCT-11).
const accountInUseSince = "0.34.0"

// switchingPerEngineSince is the release that gave each engine its own
// switch for going on at a limit.
const switchingPerEngineSince = "0.48.0"

const switchingPath = v1alpha1.Prefix + "/account-switching"

// claudeHarness is the engine whose switch is its own.
const claudeHarness = "claude-code"

// AccountSwitching is whether a bot goes on with another account at a
// usage limit (ACCT-11), by engine.
type AccountSwitching struct {
	// Claude is nil where nothing has set it yet.
	Claude *bool `json:"claude"`
	Codex  bool  `json:"codex"`
}

// loginFoldersSince is the first release whose daemon runs each Bot on
// the place's login folders. ACCT-6 is older, but a daemon of before
// names no Bot that waits, since it keeps no such folder.
const loginFoldersSince = "0.33.0"

// LeftRecords is a folder that records of runs before the login folders
// stayed in (ACCT-8).
type LeftRecords = v1alpha1.LeftRecords

// ErrNoAccounts is a harness the place keeps no accounts for (ACCT-1).
var ErrNoAccounts = errorx.New(errorx.KindNotFound,
	"the place keeps no accounts for the harness")

// EngineAccount is one login an engine runs on, read through
// v1alpha1.Account, which holds no credential (LOGIN-7).
type EngineAccount = v1alpha1.Account

// EngineAccounts reads harness's accounts in the place's order. A daemon
// older than accountsSince is ErrUnsupported, and a harness the place
// keeps no accounts for is ErrNoAccounts.
func (c *Client) EngineAccounts(ctx context.Context, harness string) ([]EngineAccount, error) {
	return c.accounts(ctx, http.MethodGet, accountsPath(harness), http.StatusOK, nil)
}

// OrderEngineAccounts sets the order of harness's accounts, which names
// each once (ACCT-2), and answers the accounts in it.
func (c *Client) OrderEngineAccounts(ctx context.Context, harness string, order []string) ([]EngineAccount, error) {
	body, err := json.Marshal(v1alpha1.AccountOrder{Order: order})
	if err != nil {
		return nil, errorx.Wrap(err, "write the order's request", errorx.KindInternal)
	}
	return c.accounts(ctx, http.MethodPut, accountsPath(harness)+"/order", http.StatusOK, body)
}

// RenameEngineAccount gives account id of harness the label (ACCT-3)
// and answers the accounts.
func (c *Client) RenameEngineAccount(ctx context.Context, harness, id, label string) ([]EngineAccount, error) {
	body, err := json.Marshal(v1alpha1.AccountLabel{Label: label})
	if err != nil {
		return nil, errorx.Wrap(err, "write the label's request", errorx.KindInternal)
	}
	return c.accounts(ctx, http.MethodPut, accountsPath(harness)+"/"+url.PathEscape(id), http.StatusOK, body)
}

// UseEngineAccount has harness's Bots run on account id once the task
// each has in hand ends (ACCT-10), and answers the accounts. A daemon
// older than accountInUseSince is ErrUnsupported.
func (c *Client) UseEngineAccount(ctx context.Context, harness, id string) ([]EngineAccount, error) {
	if err := c.requires(ctx, accountInUseSince); err != nil {
		return nil, err
	}
	body, err := json.Marshal(v1alpha1.AccountInUse{Account: id})
	if err != nil {
		return nil, errorx.Wrap(err, "write the account's request", errorx.KindInternal)
	}
	return c.accounts(ctx, http.MethodPut, accountsPath(harness)+"/in-use", http.StatusOK, body)
}

// AccountAuto reports whether a Bot goes on with another account at a
// usage limit (ACCT-11). A daemon older than switchingPerEngineSince is
// ErrUnsupported.
func (c *Client) AccountAuto(ctx context.Context) (AccountSwitching, error) {
	return c.accountAuto(ctx, http.MethodGet, nil)
}

// SetAccountAuto sets AccountAuto for the engine harness, claude-code
// or codex.
func (c *Client) SetAccountAuto(ctx context.Context, harness string, on bool) error {
	write := v1alpha1.AccountSwitchingWrite{Codex: &on}
	if harness == claudeHarness {
		write = v1alpha1.AccountSwitchingWrite{Claude: &on}
	}
	return c.writeAccountAuto(ctx, write)
}

// SettleAccountAuto sets Claude's switch where nothing has set it.
func (c *Client) SettleAccountAuto(ctx context.Context, on bool) error {
	return c.writeAccountAuto(ctx, v1alpha1.AccountSwitchingWrite{Claude: &on, IfUnset: true})
}

func (c *Client) writeAccountAuto(ctx context.Context, write v1alpha1.AccountSwitchingWrite) error {
	body, err := json.Marshal(write)
	if err != nil {
		return errorx.Wrap(err, "write the switch's request", errorx.KindInternal)
	}
	_, err = c.accountAuto(ctx, http.MethodPut, body)
	return err
}

func (c *Client) accountAuto(ctx context.Context, method string, body []byte) (AccountSwitching, error) {
	if err := c.requires(ctx, switchingPerEngineSince); err != nil {
		return AccountSwitching{}, err
	}
	a, err := sendBody(ctx, method, switchingPath, nil, nil, body)
	if err != nil {
		return AccountSwitching{}, err
	}
	if a.status != http.StatusOK {
		return AccountSwitching{}, a.failure(method, switchingPath)
	}
	var read v1alpha1.AccountSwitching
	if err := json.Unmarshal(a.body, &read); err != nil {
		return AccountSwitching{}, fmt.Errorf("read the switch's answer: %w", err)
	}
	out := AccountSwitching{Codex: read.Codex}
	if read.Claude != v1alpha1.ClaudeUnset {
		out.Claude = new(read.Claude == v1alpha1.ClaudeOn)
	}
	return out, nil
}

// OwnAccounts reads the logins of harness that are one bot's own
// (ADR-0451 decision 9), which EngineAccounts leaves out.
func (c *Client) OwnAccounts(ctx context.Context, harness string) ([]EngineAccount, error) {
	all, err := c.allAccounts(ctx, http.MethodGet, accountsPath(harness), http.StatusOK, nil)
	return slices.DeleteFunc(all, func(a EngineAccount) bool { return a.BotIdentity == "" }), err
}

// FollowAccountInUse has the Bot name run on the account in use by
// emptying its own list of accounts, by edit. A Bot whose list is empty
// is left alone, running.
func (c *Client) FollowAccountInUse(ctx context.Context, name string) error {
	return c.editUnless(ctx, name, nil,
		func(bot Described) bool { return len(bot.object.Spec.Agent.Accounts) == 0 },
		func(spec *declared.BotSpec) { spec.Agent.Accounts = nil })
}

// RemoveEngineAccount removes account id of harness and its login from
// the place (ACCT-4) and answers the accounts that remain.
func (c *Client) RemoveEngineAccount(ctx context.Context, harness, id string) ([]EngineAccount, error) {
	if _, err := c.accounts(ctx, http.MethodDelete, accountsPath(harness)+"/"+url.PathEscape(id), http.StatusNoContent, nil); err != nil {
		return nil, err
	}
	return c.EngineAccounts(ctx, harness)
}

// LeftRecords reads the folders that records of harness's runs before
// the login folders stayed in (ACCT-8). A daemon older than
// loginValuesSince is ErrUnsupported.
func (c *Client) LeftRecords(ctx context.Context, harness string) ([]LeftRecords, error) {
	if err := c.requires(ctx, loginValuesSince); err != nil {
		return nil, err
	}
	path := accountsPath(harness) + "/records"
	a, err := sendBody(ctx, http.MethodGet, path, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	if a.status != http.StatusOK {
		failure := a.failure(http.MethodGet, path)
		var refusal v1alpha1.Error
		_ = json.Unmarshal(a.body, &refusal)
		switch refusal.Error {
		case v1alpha1.ErrNotFound:
			return nil, fmt.Errorf("%w: %w", ErrNoAccounts, failure)
		case v1alpha1.ErrLoginForbidden:
			return nil, fmt.Errorf("%w: %w", ErrLoginForbidden, failure)
		}
		return nil, failure
	}
	var list v1alpha1.List[LeftRecords]
	if err := json.Unmarshal(a.body, &list); err != nil {
		return nil, fmt.Errorf("read the left records: %w", err)
	}
	return list.Items, nil
}

func accountsPath(harness string) string {
	return v1alpha1.Prefix + "/accounts/" + url.PathEscape(harness)
}

// accounts is allAccounts less the logins that are one bot's own, which
// the app offers nowhere an account of the PC is shown or chosen
// (ADR-0451 decision 9).
func (c *Client) accounts(ctx context.Context, method, path string, want int, body []byte) ([]EngineAccount, error) {
	all, err := c.allAccounts(ctx, method, path, want, body)
	return slices.DeleteFunc(all, func(a EngineAccount) bool { return a.BotIdentity != "" }), err
}

// allAccounts makes one call of an accounts route and reads the list it
// answers; a route that answers none (a 204) gives nil.
func (c *Client) allAccounts(ctx context.Context, method, path string, want int, body []byte) ([]EngineAccount, error) {
	if err := c.requires(ctx, accountsSince); err != nil {
		return nil, err
	}
	a, err := sendBody(ctx, method, path, nil, nil, body)
	if err != nil {
		return nil, err
	}
	if a.status != want {
		failure := a.failure(method, path)
		var refusal v1alpha1.Error
		_ = json.Unmarshal(a.body, &refusal)
		switch {
		case refusal.Error == v1alpha1.ErrNotFound && method == http.MethodGet:
			return nil, fmt.Errorf("%w: %w", ErrNoAccounts, failure)
		case refusal.Error == v1alpha1.ErrLoginForbidden:
			return nil, fmt.Errorf("%w: %w", ErrLoginForbidden, failure)
		}
		return nil, failure
	}
	if want == http.StatusNoContent {
		return nil, nil
	}
	var list v1alpha1.List[EngineAccount]
	if err := json.Unmarshal(a.body, &list); err != nil {
		return nil, fmt.Errorf("read the accounts' answer: %w", err)
	}
	return list.Items, nil
}
