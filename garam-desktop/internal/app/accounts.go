package app

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/lib/errorx"
)

// EngineAccountService lists, orders, renames and removes the accounts
// an engine runs on at the place (ACCT-1 to ACCT-4, ADR 0070). No
// account carries a credential: the daemon keeps every login (LOGIN-7).
type EngineAccountService struct {
	client *place.Client
	reveal func(folder string) error
}

// NewEngineAccountService returns the service over client. reveal opens
// a folder of this computer in the system's file manager.
func NewEngineAccountService(client *place.Client, reveal func(folder string) error) *EngineAccountService {
	return &EngineAccountService{client: client, reveal: reveal}
}

// accountsWait bounds an accounts call.
const accountsWait = 15 * time.Second

// AccountsState says what reading or changing the accounts came to.
type AccountsState string

// The states of an AccountsAnswer.
const (
	// AccountsRead carries the accounts as the daemon answered them.
	AccountsRead AccountsState = "read"
	// AccountsDaemonOlder is a daemon older than the accounts' release.
	AccountsDaemonOlder AccountsState = "daemonOlder"
	// AccountsNone is a harness the place keeps no accounts for.
	AccountsNone AccountsState = "none"
)

// AccountsAnswer is a harness's accounts, or why there are none to show.
type AccountsAnswer struct {
	State AccountsState `json:"state"`
	// Accounts are in the place's order, set where State is read.
	Accounts []place.EngineAccount `json:"accounts"`
	// Detail is the core's error, where State is not read.
	Detail string `json:"detail"`
}

// List reads harness's accounts.
func (s *EngineAccountService) List(ctx context.Context, harness string) (AccountsAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) ([]place.EngineAccount, error) {
		return s.client.EngineAccounts(ctx, harness)
	})
}

// Order sets the order of harness's accounts.
func (s *EngineAccountService) Order(ctx context.Context, harness string, order []string) (AccountsAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) ([]place.EngineAccount, error) {
		return s.client.OrderEngineAccounts(ctx, harness, order)
	})
}

// Rename gives an account a label.
func (s *EngineAccountService) Rename(ctx context.Context, harness, id, label string) (AccountsAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) ([]place.EngineAccount, error) {
		return s.client.RenameEngineAccount(ctx, harness, id, label)
	})
}

// Use has harness's bots run on the account id (ACCT-10).
func (s *EngineAccountService) Use(ctx context.Context, harness, id string) (AccountsAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) ([]place.EngineAccount, error) {
		return s.client.UseEngineAccount(ctx, harness, id)
	})
}

// Auto answers whether a bot goes on with another account at a usage
// limit (ACCT-11), and nothing where the place has no such switches.
func (s *EngineAccountService) Auto(ctx context.Context) (*place.AccountSwitching, error) {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	read, err := s.client.AccountAuto(ctx)
	switch {
	case errors.Is(err, place.ErrUnsupported):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &read, nil
}

// SetAuto sets what Auto answers for the engine harness.
func (s *EngineAccountService) SetAuto(ctx context.Context, harness string, on bool) error {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	return s.client.SetAccountAuto(ctx, harness, on)
}

// SettleAuto sets Claude's switch where nothing has set it.
func (s *EngineAccountService) SettleAuto(ctx context.Context, on bool) error {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	return s.client.SettleAccountAuto(ctx, on)
}

// Follow has the bot run on the account in use, after its current task,
// whatever accounts it was kept to.
func (s *EngineAccountService) Follow(ctx context.Context, bot string) error {
	return s.client.FollowAccountInUse(ctx, bot)
}

// Remove removes an account other than the engine's own login.
func (s *EngineAccountService) Remove(ctx context.Context, harness, id string) (AccountsAnswer, error) {
	return s.answer(ctx, func(ctx context.Context) ([]place.EngineAccount, error) {
		return s.client.RemoveEngineAccount(ctx, harness, id)
	})
}

// LeftRecords reads the folders that records of runs before the login
// folders stayed in (ACCT-8), none where the place says of none.
func (s *EngineAccountService) LeftRecords(ctx context.Context, harness string) ([]place.LeftRecords, error) {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	records, err := s.client.LeftRecords(ctx, harness)
	if errors.Is(err, place.ErrUnsupported) || errors.Is(err, place.ErrNoAccounts) ||
		errors.Is(err, place.ErrLoginForbidden) {
		return nil, nil
	}
	return records, err
}

// OpenLeftRecords opens each folder that records of harness's earlier
// runs stayed in. The page names no folder, so it can open these alone.
func (s *EngineAccountService) OpenLeftRecords(ctx context.Context, harness string) error {
	records, err := s.LeftRecords(ctx, harness)
	if err != nil {
		return err
	}
	for _, left := range records {
		if err := s.reveal(left.Folder); err != nil {
			return errorx.Wrap(err, "open the records' folder", errorx.KindInternal)
		}
	}
	return nil
}

// answer makes call and reads a daemon too old, or a harness without
// accounts, as an answer the page acts on; any other failure is an
// error. Accounts this account may not see are none of its own: the
// page says why once, with the login (ErrLoginForbidden).
func (s *EngineAccountService) answer(ctx context.Context,
	call func(context.Context) ([]place.EngineAccount, error)) (AccountsAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, accountsWait)
	defer cancel()
	accounts, err := call(ctx)
	if err == nil {
		return AccountsAnswer{State: AccountsRead, Accounts: accounts}, nil
	}
	answer := AccountsAnswer{Detail: err.Error()}
	switch {
	case errors.Is(err, place.ErrUnsupported):
		answer.State = AccountsDaemonOlder
	case errors.Is(err, place.ErrNoAccounts), errors.Is(err, place.ErrLoginForbidden):
		answer.State = AccountsNone
	default:
		return AccountsAnswer{}, err
	}
	return answer, nil
}
