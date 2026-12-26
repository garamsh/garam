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

// clouds are what the hub keeps of a cloud's model key: the identifier
// and the name it is kept under, of which there is one at most.
var clouds = map[Provider]struct{ id, name string }{
	ProviderFoundry: {"microsoft-foundry", "Microsoft Foundry"},
	ProviderBedrock: {"amazon-bedrock", "Amazon Bedrock"},
	ProviderVertex:  {"google-vertex-ai", "Google Vertex AI"},
}

// cloud reports whether p is one the owner's settings of Claude Code name.
func (p Provider) cloud() bool { _, is := clouds[p]; return is }

// ErrNoCloud is settings of Claude Code that name no cloud with a model.
var ErrNoCloud = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_cloud",
	"Claude Code's settings name no cloud with a model, or name several", nil)

// ErrCloudKey is a cloud there is no key of now.
var ErrCloudKey = errorx.NewWithCode(errorx.KindFailedPrecondition, "secret.no_cloud_key",
	"there is no key of the cloud; sign in to it with its own tool", nil)

// CloudSettings are a cloud as the owner's settings of Claude Code name it.
type CloudSettings struct {
	// Provider is ProviderFoundry, ProviderBedrock or ProviderVertex.
	Provider Provider
	// Resource is a Foundry resource's name, a DNS label.
	Resource string
	// Region is where Bedrock or Vertex AI is asked, and Project the one of
	// Vertex AI.
	Region  string
	Project string
	// Key is empty where the owner has to sign in to the cloud.
	Key Value
	// Models are those the bots may run, by the cloud's names, the one a
	// bot runs that chose none of them first.
	Models []string
}

// foundryDomain is the domain the model API of every resource is in.
const foundryDomain = ".services.ai.azure.com"

// host is the one host the key goes to.
func (c CloudSettings) host() string {
	switch c.Provider {
	case ProviderBedrock:
		return "bedrock-runtime." + c.Region + ".amazonaws.com"
	case ProviderVertex:
		switch c.Region {
		case "global":
			return "aiplatform.googleapis.com"
		case "eu", "us":
			return "aiplatform." + c.Region + ".rep.googleapis.com"
		}
		return c.Region + "-aiplatform.googleapis.com"
	}
	return strings.ToLower(c.Resource) + foundryDomain
}

// id is the identifier its key is kept under, which names the project of
// Vertex AI, as the host does not.
func (c CloudSettings) id() string {
	if c.Provider == ProviderVertex {
		return clouds[c.Provider].id + "-" + c.Project
	}
	return clouds[c.Provider].id
}

// where names which of the owner's it is.
func (c CloudSettings) where() string {
	switch c.Provider {
	case ProviderBedrock:
		return c.Region
	case ProviderVertex:
		return c.Project + " · " + c.Region
	}
	return strings.ToLower(c.Resource)
}

// direct is how the bot's engine asks the cloud, nil where it does as with
// any Anthropic key.
func (c CloudSettings) direct() *Direct {
	switch c.Provider {
	case ProviderBedrock:
		return &Direct{API: c.Provider, BaseURL: "https://" + c.host(), PathPrefix: "/model/", Region: c.Region}
	case ProviderVertex:
		return &Direct{API: c.Provider, BaseURL: "https://" + c.host() + "/v1", Region: c.Region, Project: c.Project,
			PathPrefix: "/v1/projects/" + c.Project + "/locations/" + c.Region + "/publishers/anthropic/models/"}
	}
	return nil
}

// Cloud is the cloud the owner runs Claude Code on, without its key.
type Cloud struct {
	// Provider is empty where the settings name none and no bot runs on one.
	Provider Provider
	// Where names which of the owner's it is: a Foundry resource, a region of
	// Bedrock, a project and region of Vertex AI.
	Where string
	// InUse says that the bots were given it.
	InUse bool
	// Gone says that the settings name the cloud in use no longer, so that
	// no bot can work on it.
	Gone bool
	// SignIn says that no bot can work on it until the owner signs in to it.
	SignIn bool
}

// WithCloud has the owner's cloud be what read answers, nil where their
// settings name none. The key is read each time the gateway is brought in
// step and kept nowhere else.
func WithCloud(read func() (*CloudSettings, error)) Option {
	return func(s *service) { s.cloud = read }
}

// readCloud reads the settings. Ones that cannot be read name none.
func (s *service) readCloud() *CloudSettings {
	if s.cloud == nil {
		return nil
	}
	read, err := s.cloud()
	if err != nil {
		slog.Warn("Claude Code's settings were not read", "error", err)
		return nil
	}
	return read
}

// live is k with the models the settings name now, and those settings,
// nil where they name another cloud or none. Any other secret is as it was.
func (s *service) live(k Secret) (Secret, *CloudSettings) {
	if !k.Provider.cloud() {
		return k, nil
	}
	read := s.readCloud()
	if read == nil || !read.is(k) {
		return k, nil
	}
	shaped, err := shape(k.Kind, k.Provider, k.Sites, read.Models, k.Limits)
	if err != nil {
		return k, nil
	}
	k.AllowedModels = shaped.AllowedModels
	return k, read
}

// is reports whether k is the kept key of c.
func (c CloudSettings) is(k Secret) bool {
	if k.Provider != c.Provider || !slices.Equal(k.Sites, []string{c.host()}) {
		return false
	}
	for i := 1; i <= suffixes; i++ {
		if k.ID == participant.Suffixed(c.id(), i) {
			return true
		}
	}
	return false
}

// valueOf is the value of k: of a cloud's key what the settings live
// answered hold, and of any other what the keyring holds. s.step is held.
func (s *service) valueOf(ctx context.Context, k Secret, cloud *CloudSettings) (Value, error) {
	if !k.Provider.cloud() {
		return s.keyring.Get(ctx, ref(k.ID))
	}
	s.cloudRead = cloud
	if cloud == nil || cloud.Key == "" {
		return "", ErrValueGone
	}
	return cloud.Key, nil
}

// kept are the secrets in identifier order, but a cloud's key last: a bot
// takes the first of its model keys, so one given a key of its own runs on
// that.
func (s *service) kept(ctx context.Context) ([]Secret, error) {
	kept, err := s.repository.List(ctx)
	slices.SortStableFunc(kept, func(a, b Secret) int {
		last := map[bool]int{true: 1}
		return last[a.Provider.cloud()] - last[b.Provider.cloud()]
	})
	return kept, err
}

// cloudKey is the kept key of the cloud the bots run on, and false where
// they run on none.
func (s *service) cloudKey(ctx context.Context) (Secret, bool, error) {
	kept, err := s.repository.List(ctx)
	if err != nil {
		return Secret{}, false, err
	}
	i := slices.IndexFunc(kept, func(k Secret) bool { return k.Provider.cloud() })
	if i < 0 {
		return Secret{}, false, nil
	}
	return kept[i], true, nil
}

// Cloud implements Service.
func (s *service) Cloud(ctx context.Context) (Cloud, error) {
	k, used, err := s.cloudKey(ctx)
	if err != nil {
		return Cloud{}, err
	}
	if !used {
		if read := s.readCloud(); read != nil {
			return Cloud{Provider: read.Provider, Where: read.where()}, nil
		}
		return Cloud{}, nil
	}
	_, read := s.live(k)
	s.step.Lock()
	defer s.step.Unlock()
	if !reflect.DeepEqual(read, s.cloudRead) {
		s.cloudRead = read
		if _, err := s.sync(ctx); err != nil {
			slog.WarnContext(ctx, "the egress gateway is not in step with Claude Code's settings yet", "error", err)
		}
	}
	if read == nil {
		return Cloud{Provider: k.Provider, Where: whereOf(k), InUse: true, Gone: true}, nil
	}
	return Cloud{Provider: k.Provider, Where: read.where(), InUse: true, SignIn: read.Key == ""}, nil
}

// whereOf is CloudSettings.where of a key whose settings are gone, as far
// as what is kept of it tells.
func whereOf(k Secret) string {
	host := strings.Join(k.Sites, "")
	switch k.Provider {
	case ProviderBedrock:
		return strings.TrimSuffix(strings.TrimPrefix(host, "bedrock-runtime."), ".amazonaws.com")
	case ProviderVertex:
		return strings.TrimPrefix(k.ID, clouds[k.Provider].id+"-")
	}
	return strings.TrimSuffix(host, foundryDomain)
}

// UseCloud implements Service.
func (s *service) UseCloud(ctx context.Context, bots []string) error {
	read := s.readCloud()
	if read == nil {
		return ErrNoCloud
	}
	if read.Key == "" {
		return ErrCloudKey
	}
	was, used, err := s.cloudKey(ctx)
	if err != nil {
		return err
	}
	if used && !read.is(was) {
		if err := s.Remove(ctx, was.ID); err != nil && !errors.Is(err, ErrGateway) {
			return err
		}
		used = false
	}
	id := was.ID
	if !used {
		if id, err = s.addCloud(ctx, *read); err != nil {
			return err
		}
	}
	return s.Granting(ctx, id, func(ctx context.Context) error {
		var failed []error
		for _, bot := range bots {
			if err := s.grants.Grant(ctx, permission.Grant{Principal: bot, Action: permission.ActionSecretUse, Resource: id}); err != nil {
				failed = append(failed, fmt.Errorf("give %s the key of the cloud: %w", bot, err))
			}
		}
		return errors.Join(failed...)
	})
}

// addCloud keeps the model key of read, without its value.
func (s *service) addCloud(ctx context.Context, read CloudSettings) (string, error) {
	added, err := shape(KindModel, read.Provider, []string{read.host()}, read.Models, Limits{})
	if err != nil {
		return "", err
	}
	added.Name, added.Uses = clouds[read.Provider].name, []Use{}
	s.step.Lock()
	defer s.step.Unlock()
	for i := 1; i <= suffixes; i++ {
		added.ID = participant.Suffixed(read.id(), i)
		if err := s.repository.Add(ctx, added); errors.Is(err, ErrTaken) {
			continue
		} else if err != nil {
			return "", err
		}
		return added.ID, s.forget(ctx, added.ID)
	}
	return "", ErrTaken
}

// GiveCloud implements Service.
func (s *service) GiveCloud(ctx context.Context, bot string) error {
	k, used, err := s.cloudKey(ctx)
	if err != nil || !used {
		return err
	}
	return s.Give(ctx, k.ID, bot)
}

// LeaveCloud implements Service.
func (s *service) LeaveCloud(ctx context.Context) error {
	k, used, err := s.cloudKey(ctx)
	if err != nil || !used {
		return err
	}
	return s.Remove(ctx, k.ID)
}
