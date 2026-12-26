package secret

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/lib/errorx"
)

// foundryID and foundryName are the identifier and the name of the model
// key of the owner's Foundry resource, of which there is one at most.
const (
	foundryID   = "claude-code-cloud"
	foundryName = "Microsoft Foundry"
)

// foundryDomain is the domain the model API of every resource is in.
const foundryDomain = ".services.ai.azure.com"

// ErrNoFoundry is settings of Claude Code that name no Foundry resource
// with a key and a model.
var ErrNoFoundry = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_foundry",
	"Claude Code's settings name no Microsoft Foundry resource with a key and a model", nil)

// FoundrySettings are a Foundry resource as the owner's settings of
// Claude Code name it.
type FoundrySettings struct {
	// Resource is its name, a DNS label.
	Resource string
	Key      Value
	// Models are its deployments the bots may run, the one a bot runs that
	// chose none of them first.
	Models []string
}

// host is the one host the key goes to.
func (f FoundrySettings) host() string { return strings.ToLower(f.Resource) + foundryDomain }

// Foundry is the owner's Foundry resource without its key.
type Foundry struct {
	// Resource is its name, empty where the settings name none and no bot
	// runs on one.
	Resource string `json:"resource"`
	// InUse says that the bots were given it.
	InUse bool `json:"inUse"`
	// Gone says that the settings name the resource in use no longer, so
	// that no bot can work on it.
	Gone bool `json:"gone"`
}

// WithFoundry has the owner's Foundry resource be what read answers, nil
// where their settings name none. The key is read each time the gateway
// is brought in step and kept nowhere else.
func WithFoundry(read func() (*FoundrySettings, error)) Option {
	return func(s *service) { s.foundry = read }
}

// readFoundry reads the settings. Ones that cannot be read name none.
func (s *service) readFoundry() *FoundrySettings {
	if s.foundry == nil {
		return nil
	}
	read, err := s.foundry()
	if err != nil {
		slog.Warn("Claude Code's settings were not read", "error", err)
		return nil
	}
	return read
}

// live is k with the models the settings name now, and those settings,
// nil where they name another resource or none. Any other secret is as it
// was.
func (s *service) live(k Secret) (Secret, *FoundrySettings) {
	if k.Provider != ProviderFoundry {
		return k, nil
	}
	read := s.readFoundry()
	if read == nil || !slices.Equal(k.Sites, []string{read.host()}) {
		return k, nil
	}
	shaped, err := shape(k.Kind, k.Provider, k.Sites, read.Models, k.Limits)
	if err != nil {
		return k, nil
	}
	k.AllowedModels = shaped.AllowedModels
	return k, read
}

// valueOf is the value of k: of a Foundry key what the settings live
// answered hold, and of any other what the keyring holds.
func (s *service) valueOf(ctx context.Context, k Secret, foundry *FoundrySettings) (Value, error) {
	if k.Provider != ProviderFoundry {
		return s.keyring.Get(ctx, ref(k.ID))
	}
	if foundry == nil {
		return "", ErrValueGone
	}
	return foundry.Key, nil
}

// kept are the secrets in identifier order, but the Foundry key last: a
// bot takes the first of its model keys, and one given a key of its own
// runs on that alone.
func (s *service) kept(ctx context.Context) ([]Secret, error) {
	kept, err := s.repository.List(ctx)
	slices.SortStableFunc(kept, func(a, b Secret) int {
		last := map[bool]int{true: 1}
		return last[a.Provider == ProviderFoundry] - last[b.Provider == ProviderFoundry]
	})
	return kept, err
}

// foundryKey is the kept key of the Foundry resource the bots run on, and
// false where they run on none.
func (s *service) foundryKey(ctx context.Context) (Secret, bool, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return Secret{}, false, err
	}
	i := slices.IndexFunc(kept, func(k Secret) bool { return k.Provider == ProviderFoundry })
	if i < 0 {
		return Secret{}, false, nil
	}
	return kept[i], true, nil
}

// Foundry implements Service.
func (s *service) Foundry(ctx context.Context) (Foundry, error) {
	k, used, err := s.foundryKey(ctx)
	if err != nil {
		return Foundry{}, err
	}
	if !used {
		if read := s.readFoundry(); read != nil {
			return Foundry{Resource: resourceOf(read.host())}, nil
		}
		return Foundry{}, nil
	}
	_, read := s.live(k)
	s.step.Lock()
	defer s.step.Unlock()
	if !reflect.DeepEqual(read, s.foundryRead) {
		if _, err := s.sync(ctx); err != nil {
			slog.WarnContext(ctx, "the egress gateway is not in step with Claude Code's settings yet", "error", err)
		}
	}
	return Foundry{Resource: resourceOf(strings.Join(k.Sites, "")), InUse: true, Gone: read == nil}, nil
}

// resourceOf is the name of the resource whose host is host.
func resourceOf(host string) string { return strings.TrimSuffix(host, foundryDomain) }

// UseFoundry implements Service.
func (s *service) UseFoundry(ctx context.Context, bots []string) error {
	read := s.readFoundry()
	if read == nil {
		return ErrNoFoundry
	}
	was, used, err := s.foundryKey(ctx)
	if err != nil {
		return err
	}
	id := was.ID
	if !used || !slices.Equal(was.Sites, []string{read.host()}) {
		if id, err = s.keepFoundry(ctx, *read, id); err != nil {
			return err
		}
	}
	return s.Granting(ctx, id, func(ctx context.Context) error {
		var failed []error
		for _, bot := range bots {
			if err := s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
				failed = append(failed, fmt.Errorf("give %s the Foundry key: %w", bot, err))
			}
		}
		return errors.Join(failed...)
	})
}

// keepFoundry keeps the model key of read, without its value, and answers
// its identifier. It takes the place of the one kept as id, where that is
// not empty: the bots given that are given this at the same moment, so
// none is without a key meanwhile and starts on a login.
func (s *service) keepFoundry(ctx context.Context, read FoundrySettings, id string) (string, error) {
	kept, err := shape(KindModel, ProviderFoundry, []string{read.host()}, read.Models, Limits{})
	if err != nil {
		return "", err
	}
	kept.ID, kept.Name, kept.Uses = id, foundryName, []Use{}
	s.step.Lock()
	defer s.step.Unlock()
	if id != "" {
		return id, s.repository.Change(ctx, kept)
	}
	for i := 1; i <= suffixes; i++ {
		kept.ID = participant.Suffixed(foundryID, i)
		if err := s.repository.Add(ctx, kept); errors.Is(err, ErrTaken) {
			continue
		} else if err != nil {
			return "", err
		}
		return kept.ID, s.forget(ctx, kept.ID)
	}
	return "", ErrTaken
}

// GiveFoundry implements Service.
func (s *service) GiveFoundry(ctx context.Context, bot string) error {
	k, used, err := s.foundryKey(ctx)
	if err != nil || !used {
		return err
	}
	return s.Give(ctx, k.ID, bot)
}

// LeaveFoundry implements Service.
func (s *service) LeaveFoundry(ctx context.Context) error {
	k, used, err := s.foundryKey(ctx)
	if err != nil || !used {
		return err
	}
	return s.Remove(ctx, k.ID)
}

// TakeFoundry implements Service.
func (s *service) TakeFoundry(ctx context.Context, bot string) error {
	k, used, err := s.foundryKey(ctx)
	if err != nil || !used {
		return err
	}
	return s.TakeBack(ctx, k.ID, bot)
}
