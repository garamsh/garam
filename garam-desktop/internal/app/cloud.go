package app

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// CloudAccount is a cloud the owner's settings of Claude Code run it on,
// which the bots on Claude Code run on where the owner chooses it (bot
// ADR 0137). It carries no credential.
type CloudAccount struct {
	// ID is which cloud it is: a secret.Provider.
	ID string `json:"id"`
	// Where names which of the owner's it is, as secret.Cloud.Where does.
	Where string `json:"where"`
	InUse bool   `json:"inUse"`
	// Gone says that the settings name it no longer, while it is in use.
	Gone bool `json:"gone"`
	// SignIn says that no bot works on it until the owner signs in to it,
	// while it is in use.
	SignIn bool `json:"signIn"`
	// Refresh says that the settings name a command that signs in to it.
	Refresh bool `json:"refresh"`
	// CanUse says that the bots can be had run on it: the daemon that runs
	// them knows how to.
	CanUse bool `json:"canUse"`
}

// CloudKeys has the key of the cloud the owner's settings name
// (cloudkey.Keys).
type CloudKeys interface {
	Read() (*claudesettings.Cloud, error)
	Renew(ctx context.Context) error
	SignIn(ctx context.Context) error
}

// CloudService shows the owner's cloud of Claude Code and has the bots
// run on it. What is in the settings stays there: it is read, and only
// the egress gateway is given the key.
type CloudService struct {
	secrets      secret.Service
	participants participant.Service
	keys         CloudKeys
	daemon       CloudDaemon
}

// CloudDaemon is the daemon that runs the bots: whether it knows how to
// run them on a cloud (place.Client).
type CloudDaemon interface {
	// RunsKeyModels answers nil where a bot runs a model its key is for.
	RunsKeyModels(ctx context.Context) error
	// RunsCloudKeys answers nil where a bot's engine asks the cloud itself.
	RunsCloudKeys(ctx context.Context) error
}

// NewCloudService returns the service over secrets, participants, keys and
// daemon.
func NewCloudService(secrets secret.Service, participants participant.Service, keys CloudKeys, daemon CloudDaemon) *CloudService {
	return &CloudService{secrets: secrets, participants: participants, keys: keys, daemon: daemon}
}

// List reads the clouds, none where the settings name none, are missing
// or cannot be read. It asks no cloud.
func (s *CloudService) List(ctx context.Context) ([]CloudAccount, error) {
	found, err := s.secrets.Cloud(ctx)
	if err != nil || found.Provider == "" {
		return []CloudAccount{}, err
	}
	named, err := s.keys.Read()
	return []CloudAccount{{ID: string(found.Provider), Where: found.Where, InUse: found.InUse, Gone: found.Gone, SignIn: found.SignIn,
		Refresh: err == nil && named != nil && named.Refresh != "", CanUse: s.runs(ctx, found.Provider) == nil}}, nil
}

// runs answers nil where the daemon can run a bot on the cloud of p.
func (s *CloudService) runs(ctx context.Context, p secret.Provider) error {
	if p == secret.ProviderFoundry {
		return s.daemon.RunsKeyModels(ctx)
	}
	return s.daemon.RunsCloudKeys(ctx)
}

// Use has every bot on Claude Code run on the cloud, in place of the
// logins, which stay as they are.
func (s *CloudService) Use(ctx context.Context) ([]CloudAccount, error) {
	found, err := s.secrets.Cloud(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.runs(ctx, found.Provider); err != nil {
		return nil, err
	}
	if err := s.keys.Renew(ctx); err != nil {
		return nil, err
	}
	all, err := s.participants.List(ctx)
	if err != nil {
		return nil, err
	}
	var bots []string
	for _, p := range all {
		if onClaudeCode(p) {
			bots = append(bots, p.ID)
		}
	}
	if err := s.secrets.UseCloud(ctx, bots); err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// Leave has every bot run on the logins again.
func (s *CloudService) Leave(ctx context.Context) ([]CloudAccount, error) {
	if err := s.secrets.LeaveCloud(ctx); err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// SignIn runs the command of the owner's settings that signs in to the
// cloud, by the owner's press alone.
func (s *CloudService) SignIn(ctx context.Context) ([]CloudAccount, error) {
	if err := s.keys.SignIn(ctx); err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// FollowCloud keeps the key of a cloud in use from ending, once at each
// tick and before the first, until ctx ends. It runs no command of the
// settings.
func FollowCloud(ctx context.Context, secrets secret.Service, keys CloudKeys, tick <-chan time.Time) {
	for {
		followCloud(ctx, secrets, keys)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

func followCloud(ctx context.Context, secrets secret.Service, keys CloudKeys) {
	used, err := secrets.Cloud(ctx)
	if err == nil && used.InUse && !used.Gone {
		if err = keys.Renew(ctx); err == nil {
			_, err = secrets.Cloud(ctx)
		}
	}
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "the key of Claude Code's cloud was not renewed", "error", err)
	}
}

// onClaudeCode reports whether p is a bot that runs on Claude Code.
func onClaudeCode(p participant.Participant) bool {
	return p.Kind == participant.KindBot && cmp.Or(p.Harness, engine.Default) == claudeCode
}

// claudeCode is the engine whose settings name the clouds.
const claudeCode = "claude-code"

// CloudOf reads the cloud of keys as the secrets take it.
func CloudOf(keys CloudKeys) func() (*secret.CloudSettings, error) {
	return func() (*secret.CloudSettings, error) {
		found, err := keys.Read()
		if err != nil || found == nil {
			return nil, err
		}
		return &secret.CloudSettings{Provider: secret.Provider(found.Kind), Resource: found.Resource, Region: found.Region,
			Project: found.Project, Key: secret.Value(found.Key), Models: found.Models}, nil
	}
}

// lateCloud is the secrets, which are made after the participants.
type lateCloud struct{ secrets secret.Service }

// give has p run on the cloud the other bots run on. One it could not be
// given to is made all the same, and runs on a login.
func (l *lateCloud) give(ctx context.Context, p participant.Participant) {
	if l.secrets == nil || !onClaudeCode(p) {
		return
	}
	if err := l.secrets.GiveCloud(context.WithoutCancel(ctx), p.ID); err != nil {
		slog.WarnContext(ctx, "the bot was not given the cloud the others run on", "bot", p.ID, "error", err)
	}
}

// take has p run on the cloud no more where it has left Claude Code, so
// that no other engine of the same model API runs on it.
func (l *lateCloud) take(ctx context.Context, p participant.Participant) {
	if l.secrets == nil || p.Kind != participant.KindBot || onClaudeCode(p) {
		return
	}
	if err := l.secrets.TakeCloud(context.WithoutCancel(ctx), p.ID); err != nil {
		slog.WarnContext(ctx, "the cloud was not taken back from the bot", "bot", p.ID, "error", err)
	}
}

// cloudParticipants is a participant.Service whose new bots, and those
// moved to Claude Code, run on the cloud the others run on.
type cloudParticipants struct {
	participant.Service
	cloud *lateCloud
}

// CreateBot implements participant.Service.
func (p cloudParticipants) CreateBot(ctx context.Context, bot participant.NewBot) (participant.Participant, error) {
	made, err := p.Service.CreateBot(ctx, bot)
	if err == nil {
		p.cloud.give(ctx, made)
	}
	return made, err
}

// SetEngine implements participant.Service.
func (p cloudParticipants) SetEngine(ctx context.Context, id, harness string) (participant.Participant, error) {
	set, err := p.Service.SetEngine(ctx, id, harness)
	if err == nil {
		p.cloud.give(ctx, set)
		p.cloud.take(ctx, set)
	}
	return set, err
}
