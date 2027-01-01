package secret

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// suffixes bounds the search for a free identifier.
const suffixes = 1000

// refPrefix starts the keyring reference of a secret's value.
const refPrefix = "secret/"

// ref is the keyring reference of the value of the secret id.
func ref(id string) string { return refPrefix + id }

func (s *service) Add(ctx context.Context, n NewSecret) (Secret, error) {
	name, err := checkName(n.Name)
	if err != nil {
		return Secret{}, err
	}
	if n.Value == "" || len(n.Value) > MaxValueBytes {
		return Secret{}, ErrNoValue
	}
	if n.Kind == KindOther {
		return Secret{}, ErrNoRoute
	}
	if n.Provider.cloud() {
		return Secret{}, ErrKind
	}
	shaped, err := shape(n.Kind, n.Provider, n.Sites, n.AllowedModels, n.Limits)
	if err != nil {
		return Secret{}, err
	}
	if shaped.Kind == KindModel && isOAuthToken(n.Value) {
		return Secret{}, ErrOAuthToken
	}
	if err := s.keyring.Available(ctx); err != nil {
		return Secret{}, err
	}
	s.step.Lock()
	defer s.step.Unlock()
	base := participant.Slug(name, "secret")
	for i := 1; i <= suffixes; i++ {
		added := shaped
		added.ID, added.Name, added.Uses = participant.Suffixed(base, i), name, []Use{}
		err := s.repository.Add(ctx, added)
		if errors.Is(err, ErrTaken) {
			continue
		}
		if err != nil {
			return Secret{}, err
		}
		if err := s.settle(ctx, added.ID, Value(n.Value)); err != nil {
			if removeErr := s.repository.Remove(ctx, added.ID); removeErr != nil {
				return Secret{}, errors.Join(err, removeErr)
			}
			return Secret{}, err
		}
		return added, s.syncAfter(ctx, added.ID)
	}
	return Secret{}, ErrTaken
}

// settle forgets what an earlier secret of the identifier id left on
// it, then keeps value in the keyring.
func (s *service) settle(ctx context.Context, id string, value Value) error {
	if err := s.forget(ctx, id); err != nil {
		return err
	}
	return s.keyring.Set(ctx, ref(id), value)
}

// forget closes the open grant requests for the secret id, then takes
// back every grant of it: a request granted before the first step is
// taken back by the second, and one answered after it is no longer
// open.
func (s *service) forget(ctx context.Context, id string) error {
	s.end(id, "")
	if err := s.requests.DeclineAll(ctx, permission.ActionSecretUse, id); err != nil {
		return err
	}
	return s.grants.RevokeAll(ctx, permission.ActionSecretUse, id)
}

func (s *service) List(ctx context.Context) ([]Secret, error) {
	kept, err := s.kept(ctx)
	if err != nil {
		return nil, err
	}
	for i := range kept {
		kept[i], _ = s.live(kept[i])
		if kept[i].Uses, err = s.uses(ctx, kept[i]); err != nil {
			return nil, err
		}
		kept[i].Unread = s.usage != nil && kept[i].Limits.TokensPerDay > 0 && s.usage.Unread()
	}
	return kept, nil
}

// uses answers the bots given the secret k, each, for a model key, with
// what it used of each model through its binding.
func (s *service) uses(ctx context.Context, k Secret) ([]Use, error) {
	id := k.ID
	bots, err := s.grants.Principals(ctx, permission.ActionSecretUse, id)
	if err != nil {
		return nil, err
	}
	spent, err := s.spentUses(ctx)
	if err != nil {
		return nil, err
	}
	var off []string
	if k.Kind == KindHTTP {
		if off, err = s.repository.KeptFromWorkers(ctx, id); err != nil {
			return nil, err
		}
	}
	uses := []Use{}
	for _, bot := range bots {
		_, over := spent[use{bot: bot, secret: id}]
		use := Use{Bot: bot, Spent: over}
		if k.Kind == KindHTTP {
			on := !slices.Contains(off, bot)
			use.ForWorkers = &on
		}
		if k.Kind == KindModel {
			use.Usage = []ModelUsage{}
			if s.usage != nil {
				use.Usage = s.usage.Of(GatewayName(id, bot))
			}
		}
		uses = append(uses, use)
	}
	return uses, nil
}

// Change keeps the new value first, so a keyring that refuses it leaves
// the secret as it was.
func (s *service) Change(ctx context.Context, id string, c Change) (Secret, error) {
	name, err := checkName(c.Name)
	if err != nil {
		return Secret{}, err
	}
	if len(c.Value) > MaxValueBytes {
		return Secret{}, ErrNoValue
	}
	s.step.Lock()
	defer s.step.Unlock()
	was, err := s.repository.Get(ctx, id)
	if err != nil {
		return Secret{}, err
	}
	if was.Provider.cloud() {
		// Its key, its site and its models are the settings' to say.
		if c.Value != "" {
			return Secret{}, ErrKind
		}
		c.Sites, c.AllowedModels = was.Sites, was.AllowedModels
		if was.Provider != ProviderFoundry {
			// The gateway counts no tokens of it.
			c.Limits = Limits{}
		}
	}
	changed, err := shape(was.Kind, was.Provider, c.Sites, c.AllowedModels, c.Limits)
	if err != nil {
		return Secret{}, err
	}
	if was.Kind == KindModel && isOAuthToken(c.Value) {
		return Secret{}, ErrOAuthToken
	}
	if c.Value != "" {
		if err := s.keyring.Set(ctx, ref(id), Value(c.Value)); err != nil {
			return Secret{}, err
		}
	}
	changed.ID, changed.Name, changed.Account = id, name, was.Account
	if err := s.repository.Change(ctx, changed); err != nil {
		return Secret{}, err
	}
	if changed.Uses, err = s.uses(ctx, changed); err != nil {
		return Secret{}, err
	}
	return changed, s.syncAfter(ctx, id)
}

// Remove deletes the keyring entry, then the grant requests and the
// grants, then the secret, so a removal that stops part way is finished
// by removing again. The gateway forgets it last: one it did not forget
// is forgotten when the hub next brings it in step.
func (s *service) Remove(ctx context.Context, id string) error {
	s.step.Lock()
	defer s.step.Unlock()
	was, err := s.repository.Get(ctx, id)
	if err != nil {
		return err
	}
	// A cloud's key was never in the keyring, which may be locked or
	// absent.
	if !was.Provider.cloud() {
		if err := s.keyring.Delete(ctx, ref(id)); err != nil {
			return err
		}
	}
	if err := s.forget(ctx, id); err != nil {
		return err
	}
	if err := s.repository.Remove(ctx, id); err != nil {
		return err
	}
	if was.Kind == KindOther {
		return nil
	}
	return s.syncAfter(ctx, id)
}

// checkName answers name trimmed, or ErrNoName.
func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameRunes {
		return "", ErrNoName
	}
	return name, nil
}
