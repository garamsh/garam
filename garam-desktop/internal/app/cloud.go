package app

import (
	"cmp"
	"context"
	"log/slog"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/lib/errorx"
)

// CloudFoundry is the CloudAccount.ID of a Microsoft Foundry resource.
const CloudFoundry = "foundry"

// CloudAccount is a cloud the owner's settings of Claude Code run it on,
// which the bots on Claude Code run on where the owner chooses it (bot
// ADR 0137). It carries no credential.
type CloudAccount struct {
	ID string `json:"id"`
	// Where names which of the owner's it is: a Foundry resource.
	Where string `json:"where"`
	InUse bool   `json:"inUse"`
	// Gone says that the settings name it no longer, while it is in use.
	Gone bool `json:"gone"`
	// CanUse says that the bots can be had run on it: the daemon that runs
	// them knows how to.
	CanUse bool `json:"canUse"`
}

// CloudService shows the owner's clouds of Claude Code and has the bots
// run on one. What is in the settings stays there: it is read, and only
// the egress gateway is given the key.
type CloudService struct {
	secrets      secret.Service
	participants participant.Service
	runs         func(context.Context) error
	home         func() (string, error)
}

// NewCloudService returns the service over secrets and participants. runs
// answers nil where the daemon has a bot run the models its key is for,
// and home the folder the settings are in.
func NewCloudService(secrets secret.Service, participants participant.Service, runs func(context.Context) error,
	home func() (string, error)) *CloudService {
	return &CloudService{secrets: secrets, participants: participants, runs: runs, home: home}
}

// List reads the clouds, none where the settings name none, are missing
// or cannot be read.
func (s *CloudService) List(ctx context.Context) ([]CloudAccount, error) {
	found, err := s.secrets.Foundry(ctx)
	if err != nil || found.Resource == "" {
		return []CloudAccount{}, err
	}
	return []CloudAccount{{ID: CloudFoundry, Where: found.Resource, InUse: found.InUse, Gone: found.Gone,
		CanUse: s.runs(ctx) == nil}}, nil
}

// Coming answers the clouds the settings have Claude Code run on that no
// bot can run on yet (claudesettings.Coming), and none where the settings
// cannot be read.
func (s *CloudService) Coming(ctx context.Context) ([]string, error) {
	home, err := s.home()
	if err != nil {
		return nil, err
	}
	coming, err := claudesettings.Coming(home)
	if err != nil {
		slog.WarnContext(ctx, "Claude Code's settings were not read", "error", err)
		return []string{}, nil
	}
	return coming, nil
}

// Use has every bot on Claude Code run on the cloud, in place of the
// logins, which stay as they are.
func (s *CloudService) Use(ctx context.Context) ([]CloudAccount, error) {
	if err := s.runs(ctx); err != nil {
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
	if err := s.secrets.UseFoundry(ctx, bots); err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// Leave has every bot run on the logins again.
func (s *CloudService) Leave(ctx context.Context) ([]CloudAccount, error) {
	if err := s.secrets.LeaveFoundry(ctx); err != nil {
		return nil, err
	}
	return s.List(ctx)
}

// onClaudeCode reports whether p is a bot that runs on Claude Code.
func onClaudeCode(p participant.Participant) bool {
	return p.Kind == participant.KindBot && cmp.Or(p.Harness, engine.Default) == claudeCode
}

// claudeCode is the engine whose settings name the clouds.
const claudeCode = "claude-code"

// FoundryOf reads the Foundry resource of the settings in home.
func FoundryOf(home func() (string, error)) func() (*secret.FoundrySettings, error) {
	return func() (*secret.FoundrySettings, error) {
		dir, err := home()
		if err != nil {
			return nil, err
		}
		found, err := claudesettings.Read(dir)
		if err != nil || found == nil {
			return nil, err
		}
		return &secret.FoundrySettings{Resource: found.Resource, Key: secret.Value(found.Key), Models: found.Models}, nil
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
	if err := l.secrets.GiveFoundry(context.WithoutCancel(ctx), p.ID); err != nil {
		slog.WarnContext(ctx, "the bot was not given the cloud the others run on", "bot", p.ID, "error", err)
	}
}

// take has p run on the cloud no more where it has left Claude Code, so
// that no other engine of the same model API runs on it.
func (l *lateCloud) take(ctx context.Context, p participant.Participant) {
	if l.secrets == nil || p.Kind != participant.KindBot || onClaudeCode(p) {
		return
	}
	if err := l.secrets.TakeFoundry(context.WithoutCancel(ctx), p.ID); err != nil {
		slog.WarnContext(ctx, "the cloud was not taken back from the bot", "bot", p.ID, "error", err)
	}
}

// cloudParticipants is a participant.Service whose new bots, and those
// moved to Claude Code, run on the cloud the others run on.
type cloudParticipants struct {
	participant.Service
	cloud *lateCloud
}

// Retire implements participant.Service. Every secret given to the bot
// is taken back first, and one whose secrets stayed given is not
// retired: a grant goes by its name, which a later bot may take.
func (p cloudParticipants) Retire(ctx context.Context, id string) error {
	if p.cloud.secrets != nil {
		if err := p.cloud.secrets.TakeAllBack(ctx, id); err != nil {
			return errorx.Wrap(err, "take back the bot's secrets")
		}
	}
	return p.Service.Retire(ctx, id)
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
