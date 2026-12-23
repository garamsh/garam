package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// accountsSince is the release that added engine accounts (ACCT-1 to
// ACCT-4).
const accountsSince = "0.10.0"

// loginValuesSince is the release that added the Bots that wait for a
// sign-in (ACCT-6) and the folders records stayed in (ACCT-8).
const loginValuesSince = "0.28.0"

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

// accounts makes one call of an accounts route and reads the list it
// answers; a route that answers none (a 204) gives nil.
func (c *Client) accounts(ctx context.Context, method, path string, want int, body []byte) ([]EngineAccount, error) {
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
