package secret

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// Sides answers the workers there are (ADR-0505 decisions 15 to 17).
//
// What answers them holds to this:
//
//   - Every worker that is not exported is answered, waiting, asking or
//     at work: one left out loses its bot's model link, and would run on
//     the owner's login. InHand is set for a turn in hand alone, and a
//     worker that waits or asks has none.
//   - The stop of the bot, the stop switch, a change of isolation, the
//     removal of its chat or of the bot, an export and the end of the six
//     hours are unknown here: each clears InHand itself.
//   - Workers reads what is stored and asks no daemon, and is right
//     before the first SyncGateway.
//   - It is called while a step of the secrets is held, so it calls
//     nothing of Service, and no lock it takes and no database
//     transaction is held over a call of Service.
//   - A side's name is one on this PC, is never used again, and is no
//     bot's and no errand's.
//   - The Secrets of a worker with a mark of outside words, or one an
//     automation started, are empty (decisions 8 and 17). Nothing here
//     checks it.
//   - A side's tool calls do not go to Send or to list_secrets, which
//     judge outside the gateway.
type Sides interface {
	Workers(ctx context.Context) ([]SideUse, error)
}

// SideUse is a worker: Side is its name, Bot that of the bot it works
// for, InHand whether a turn of it is in hand, and Secrets the
// identifiers of those picked for it.
type SideUse struct {
	Side, Bot string
	InHand    bool
	Secrets   []string
}

// errOddWorker is a worker answered by Sides that none is lent to.
var errOddWorker = errorx.New(errorx.KindInternal, "a worker has no name of its own")

// errStayed is a copy that was to go and may be in the gateway still.
var errStayed = errors.New("a copy that was to go may be in the gateway")

// Picked is a secret picked for a worker, as the worker's record keeps
// it: its identifier and name, and nothing of its value.
type Picked struct{ ID, Name string }

var (
	// ErrPickNotHeld is a name picked for a worker that names no HTTP
	// secret the bot is given.
	ErrPickNotHeld = errorx.New(errorx.KindNotFound, "you are given no http secret of that name")
	// ErrPickKeptFromWorkers is a secret picked for a worker whose switch
	// "Give to workers too" is off.
	ErrPickKeptFromWorkers = errorx.New(errorx.KindPermissionDenied, "the owner keeps that secret from your workers")
	// ErrPickNotAllowed is a secret picked for a worker that the
	// permission check refuses the bot now.
	ErrPickNotAllowed = errorx.New(errorx.KindPermissionDenied, "you are not allowed that secret now")
	// ErrPickAmbiguous is a name picked for a worker that several secrets
	// bear.
	ErrPickAmbiguous = errorx.New(errorx.KindFailedPrecondition, "several of your secrets bear that name; ask the owner to rename one")
)

// PickForWorker implements Service.
func (s *service) PickForWorker(ctx context.Context, bot string, names []string) ([]Picked, error) {
	all, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	picked, seen := []Picked{}, map[string]bool{}
	on, err := s.GrantedToWorkers(ctx, bot)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if seen[name] {
			continue
		}
		seen[name] = true
		var found []Secret
		for _, k := range on {
			if k.Name == name {
				found = append(found, k)
			}
		}
		if len(found) > 1 {
			return nil, errorx.Wrap(ErrPickAmbiguous, name)
		}
		if len(found) == 1 {
			picked = append(picked, Picked{ID: found[0].ID, Name: name})
			continue
		}
		why, err := s.whyNotPicked(ctx, bot, name, all)
		if err != nil {
			return nil, err
		}
		return nil, errorx.Wrap(why, name)
	}
	return picked, nil
}

// whyNotPicked is why name, which GrantedToWorkers has no secret of, is
// not picked for a worker of bot, of the secrets all.
func (s *service) whyNotPicked(ctx context.Context, bot, name string, all []Secret) (error, error) {
	why := ErrPickNotHeld
	for _, k := range all {
		if k.Kind != KindHTTP || k.Name != name {
			continue
		}
		off, err := s.repository.KeptFromWorkers(ctx, k.ID)
		if err != nil {
			return nil, err
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		if slices.Contains(off, bot) {
			return ErrPickKeptFromWorkers, nil
		}
		why = ErrPickNotAllowed
	}
	return why, nil
}

// lendable answers, by a bot's use of a secret, the workers it lends the
// secret to now: those with a turn in hand that picked it, where its
// switch for the bot is on. Whether the bot holds the secret and is
// allowed it now is the caller's to tell. It keeps in s.known the bot of
// every worker, whose model they reach. A worker whose name is not its
// own is lent nothing and is told of in the error, beside what the others
// are lent. Where the workers cannot be told it answers nil and why, and
// s.known stays as it was. s.step is held.
func (s *service) lendable(ctx context.Context) (map[use][]string, error) {
	if s.sides == nil {
		return nil, nil
	}
	sides, err := s.sides.Workers(ctx)
	if err != nil {
		return nil, fmt.Errorf("the workers: %w", err)
	}
	taken, err := s.botNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("the workers' names: %w", err)
	}
	sides = slices.SortedFunc(slices.Values(sides), func(a, b SideUse) int {
		return cmp.Or(strings.Compare(a.Side, b.Side), strings.Compare(a.Bot, b.Bot))
	})
	named := map[string]int{}
	for _, side := range sides {
		taken[side.Bot] = true
		named[side.Side]++
	}
	lent, known := map[use][]string{}, map[string]string{}
	var odd []error
	for _, side := range sides {
		if side.Side == "" || side.Bot == "" || taken[side.Side] {
			odd = append(odd, fmt.Errorf("%w: %q of %q", errOddWorker, side.Side, side.Bot))
			continue
		}
		// One answered twice keeps a model link, so that it does not run
		// on the owner's login.
		if _, ok := known[side.Side]; !ok {
			known[side.Side] = side.Bot
		}
		if named[side.Side] > 1 {
			odd = append(odd, fmt.Errorf("%w: %q is answered twice", errOddWorker, side.Side))
			continue
		}
		if !side.InHand {
			continue
		}
		for _, id := range slices.Compact(slices.Sorted(slices.Values(side.Secrets))) {
			off, err := s.repository.KeptFromWorkers(ctx, id)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(off, side.Bot) {
				u := use{bot: side.Bot, secret: id}
				lent[u] = append(lent[u], side.Side)
			}
		}
	}
	s.known = known
	return lent, errors.Join(odd...)
}

// botNames are the names that are no worker's: the bots given a secret,
// the errands' bots and theirs, and the chats' side Bots.
func (s *service) botNames(ctx context.Context) (map[string]bool, error) {
	uses, err := s.usesOf(ctx, "")
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, u := range uses {
		names[u.bot] = true
	}
	others, err := s.errandsAndChats(ctx)
	if err != nil {
		return nil, err
	}
	for bot, sides := range others {
		names[bot] = true
		for _, side := range sides {
			names[side] = true
		}
	}
	return names, nil
}

// errandsAndChats are the errands' bots and the chats' side Bots, by the
// bot each works for.
func (s *service) errandsAndChats(ctx context.Context) (map[string][]string, error) {
	all := map[string][]string{}
	if s.errands != nil {
		errands, err := s.errands(ctx)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, errands)
	}
	chats, err := s.chatsByBot(ctx)
	if err != nil {
		return nil, err
	}
	for bot, sides := range chats {
		all[bot] = append(slices.Clip(all[bot]), sides...)
	}
	return all, nil
}

// sidesByBot are the errands' bots, the chats' side Bots and the known
// workers, by the bot each works for.
func (s *service) sidesByBot(ctx context.Context) (map[string][]string, error) {
	all, err := s.errandsAndChats(ctx)
	if err != nil {
		return nil, err
	}
	for _, side := range slices.Sorted(maps.Keys(s.known)) {
		bot := s.known[side]
		all[bot] = append(slices.Clip(all[bot]), side)
	}
	return all, nil
}

// dropLent takes the copies of the secret id the workers of bot were
// given out of the gateway at once. The first that fails ends it: each
// waits for the gateway, and the others' steps wait for this one.
// s.step is held.
func (s *service) dropLent(ctx context.Context, id, bot string) error {
	return s.dropGiven(ctx, func(u use) bool { return u.secret == id && s.leads[u.bot] == bot })
}

// dropAllLent takes every worker's copy out of the gateway, where the
// workers cannot be checked. It reads no database and outlives ctx.
// s.step is held.
func (s *service) dropAllLent(ctx context.Context) error {
	return s.dropGiven(context.WithoutCancel(ctx), func(u use) bool { return s.leads[u.bot] != "" })
}

func (s *service) dropGiven(ctx context.Context, goes func(use) bool) error {
	for u := range s.given {
		if !goes(u) {
			continue
		}
		if _, err := s.gateway.Drop(ctx, u.secret, u.bot); err != nil {
			return gatewayFailed(err)
		}
		delete(s.given, u)
	}
	return nil
}

// GrantedToWorkers implements Service.
func (s *service) GrantedToWorkers(ctx context.Context, bot string) ([]Secret, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	granted := []Secret{}
	for _, k := range kept {
		if k.Kind != KindHTTP {
			continue
		}
		// The switch is read before the grant: one taken back in between
		// takes the switch with it, and read last it would say on.
		off, err := s.repository.KeptFromWorkers(ctx, k.ID)
		if err != nil {
			return nil, err
		}
		bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, k.ID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(bots, bot) {
			continue
		}
		if slices.Contains(off, bot) {
			continue
		}
		if s.allowed != nil {
			// What the bot is not allowed now, its workers are not given.
			ok, _, err := s.allowed(ctx, bot, k.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		granted = append(granted, k)
	}
	return granted, nil
}

// SetForWorkers implements Service.
func (s *service) SetForWorkers(ctx context.Context, id, bot string, on bool) error {
	s.step.Lock()
	defer s.step.Unlock()
	kept, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	if kept.Kind != KindHTTP {
		return ErrNoSwitch
	}
	bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, id)
	if err != nil {
		return err
	}
	if !slices.Contains(bots, bot) {
		return permission.ErrNotGiven
	}
	if err := s.repository.SetForWorkers(ctx, id, bot, on); err != nil || s.sides == nil {
		return err
	}
	// A worker with a turn in hand has the change at once.
	var dropErr error
	if !on {
		dropErr = s.dropLent(ctx, id, bot)
	}
	_, err = s.sync(ctx)
	if err == nil {
		return nil
	}
	// A locked keyring holds nothing back that a switch turned off takes.
	if !on && dropErr == nil && errors.Is(err, ErrKeyringLocked) && !errors.Is(err, errStayed) {
		if s.asked {
			return nil
		}
		// Before the first check the sync left what an app before this
		// one gave.
		return gatewayFailed(s.gateway.Leave(ctx, nil, nil))
	}
	if dropErr != nil {
		return errors.Join(dropErr, err)
	}
	return err
}
