package app

import (
	"context"
	"slices"

	"github.com/garamsh/garam/lib/grn"
	"github.com/garamsh/garam/platform/internal/policyrelay"
)

// DeploymentActor is who a purge a server command makes is recorded as.
var DeploymentActor = grn.NewIn(grn.RootOwner, "iam", "user", "server-command")

// BotTokens revokes the bot tokens an installation's instances hold,
// which a withdrawal of bot hosting does.
type BotTokens interface {
	RevokeInstallationBotTokens(ctx context.Context, installation grn.GRN) error
}

// Lifecycle takes away what an app's change or deletion ends, in every
// organization. A route and a server command run the same one.
type Lifecycle struct {
	Store     Store
	Policies  policyrelay.Service
	BotTokens BotTokens
}

// Removed is an installation Lifecycle deleted, with its instances.
type Removed struct {
	Installation grn.GRN
	Instances    []grn.GRN
}

// Uninstall takes away, for actor, every policy naming the
// installation or one of its instances, whoever wrote it (ADR-0192
// decision 4), then deletes the installation with its instances, then
// purges again, for a policy written or an instance created between
// the two, and answers the instances it removed. A failure of the
// first purge leaves the installation standing, so the uninstall can
// be asked again.
func (l Lifecycle) Uninstall(ctx context.Context, actor grn.GRN, installation *Installation) ([]grn.GRN, error) {
	held, err := l.Store.ListInstances(ctx, installation.GRN)
	if err != nil {
		return nil, err
	}
	entities := []grn.GRN{installation.GRN}
	for _, i := range held {
		entities = append(entities, i.GRN)
	}
	purge := policyrelay.Purge{Actor: actor, Org: installation.Organization, Entities: entities}
	if _, err := l.Policies.Purge(ctx, purge); err != nil {
		return nil, err
	}
	removed, err := l.Store.DeleteInstallation(ctx, installation.GRN)
	if err != nil {
		return nil, err
	}
	purge.Entities = append([]grn.GRN{installation.GRN}, removed...)
	if _, err := l.Policies.Purge(ctx, purge); err != nil {
		return nil, err
	}
	return removed, nil
}

// Withdraw takes from every installation of a what its approved
// request no longer holds: the permit of each dropped action, and bot
// hosting with the bot tokens minted under it (ADR-0192 decision 4). It
// adds nothing, and running it again completes one that failed.
func (l Lifecycle) Withdraw(ctx context.Context, actor grn.GRN, a *App) error {
	installations, err := l.Store.ListAppInstallations(ctx, a.GRN)
	if err != nil {
		return err
	}
	for _, i := range installations {
		if err := l.withdrawFrom(ctx, actor, a, i); err != nil {
			return err
		}
	}
	return nil
}

func (l Lifecycle) withdrawFrom(ctx context.Context, actor grn.GRN, a *App, i *Installation) error {
	purge := policyrelay.Purge{Actor: actor, Org: i.Organization, Entities: []grn.GRN{i.GRN}}
	kept := []string{}
	for _, action := range i.AcceptedActions {
		if slices.Contains(a.RequestedActions, action) {
			kept = append(kept, action)
			continue
		}
		purge.Within = i.grantIDPrefix(action)
		if _, err := l.Policies.Purge(ctx, purge); err != nil {
			return err
		}
	}
	if len(kept) != len(i.AcceptedActions) {
		if err := l.Store.SetAcceptedActions(ctx, i.GRN, kept); err != nil {
			return err
		}
	}
	if a.RequestsBotHosting {
		return nil
	}
	purge.Within = i.BotHostGrantID()
	gone, err := l.Policies.Purge(ctx, purge)
	if err != nil || len(gone) == 0 || l.BotTokens == nil {
		return err
	}
	return l.BotTokens.RevokeInstallationBotTokens(ctx, i.GRN)
}

// Delete uninstalls a from every organization and then deletes its
// record, which takes its keys and every token of it.
func (l Lifecycle) Delete(ctx context.Context, actor grn.GRN, a *App) ([]Removed, error) {
	removed, err := l.uninstallWhere(ctx, actor, a, func(*Installation) bool { return true })
	if err != nil {
		return removed, err
	}
	return removed, l.Store.DeleteApp(ctx, a.GRN)
}

// UninstallElsewhere uninstalls a from every organization but its
// owner's, which an unpublished app is no longer installable in.
func (l Lifecycle) UninstallElsewhere(ctx context.Context, actor grn.GRN, a *App) ([]Removed, error) {
	return l.uninstallWhere(ctx, actor, a, func(i *Installation) bool {
		return i.Organization.Identifier != a.GRN.Organization
	})
}

func (l Lifecycle) uninstallWhere(ctx context.Context, actor grn.GRN, a *App, takes func(*Installation) bool) ([]Removed, error) {
	installations, err := l.Store.ListAppInstallations(ctx, a.GRN)
	if err != nil {
		return nil, err
	}
	var removed []Removed
	for _, i := range installations {
		if !takes(i) {
			continue
		}
		instances, err := l.Uninstall(ctx, actor, i)
		if err != nil {
			return removed, err
		}
		removed = append(removed, Removed{Installation: i.GRN, Instances: instances})
	}
	return removed, nil
}
