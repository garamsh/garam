package hostworkspace

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// LabelBotName is the label that names the Bot a workspace is of.
const LabelBotName = "bot.garam.sh/bot-name"

// LabelAccount is the label of a claude-code workspace's spec that names the Claude account the
// daemon chose for it: a folder of Config.ClaudeAccounts, or DefaultAccount for Config.LoginDir (bot
// ADR 0077). A spec without it is the default account's.
const LabelAccount = "bot.garam.sh/engine-account"

// DefaultAccount is the account that is the PC's own Claude folder.
const DefaultAccount = "default"

// SwitchAccount moves the claude-code workspaces of the Bot bot to the Claude account id, so their
// next start binds that account's folder (bot ADR 0077 decision 4). It answers how many workspaces it
// moved. Another engine has one login folder, the PC's own, and no account to switch to.
func (p *Provider) SwitchAccount(ctx context.Context, bot, id string) (int, error) {
	return p.switchClaude(ctx, bot, id)
}

// loginStops tells the caller that the workspace, where it runs, is stopped over its login.
func (p *Provider) loginStops(name v1alpha1.Name, bot string) {
	p.mu.Lock()
	runs := p.live[name] != nil
	p.mu.Unlock()
	if runs && bot != "" && p.cfg.LoginStops != nil {
		p.cfg.LoginStops(bot)
	}
}

// claudeSwitchGrace is how long a Claude workspace gets to end its work before its sandbox is killed
// when the daemon moves it to another account's folder.
const claudeSwitchGrace = 10 * time.Second

// switchClaude moves the Claude workspaces of the Bot bot, running or not, to the account id: it
// rewrites the account label of each one's record and stops one that runs, so its next start binds
// the folder of id. A folder is bound at start and the person's sign-in in it is Claude Code's, so
// the daemon neither copies nor reads anything in it (bot ADR 0077 decision 4). It answers how many
// workspaces it moved.
func (p *Provider) switchClaude(ctx context.Context, bot, id string) (int, error) {
	if !p.claudeFolders() {
		return 0, nil
	}
	folder := p.claudeAccountFolder
	if p.cfg.Logins != "" {
		folder = func(id string) (string, error) { return p.accountFolder(ClaudeHarness, id) }
	}
	if _, err := folder(id); err != nil {
		return 0, err
	}
	p.mu.Lock()
	names, err := p.cfg.names()
	p.mu.Unlock()
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, name := range names {
		changed, err := p.moveClaude(ctx, name, bot, id)
		if err != nil {
			return moved, err
		}
		if changed {
			moved++
		}
	}

	return moved, nil
}

// moveClaude rewrites the account label of one Claude workspace of the Bot bot to id and stops it
// when it runs. It answers whether the workspace was on another account.
func (p *Provider) moveClaude(ctx context.Context, name v1alpha1.Name, bot, id string) (bool, error) {
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	if errors.Is(err, v1alpha1.ErrNotFound) {
		p.mu.Unlock()
		return false, nil
	}
	if err != nil {
		p.mu.Unlock()
		return false, err
	}
	have := rec.Spec.Labels[LabelAccount]
	if have == "" && p.cfg.Logins != "" {
		// It runs on no login, and is given none here.
		p.mu.Unlock()
		return false, nil
	}
	if have == "" {
		have = DefaultAccount
	}
	if p.engine(rec.Spec) != nil || rec.Spec.Labels[LabelBotName] != bot || have == id {
		p.mu.Unlock()
		return false, nil
	}
	labels := make(map[string]string, len(rec.Spec.Labels))
	for k, v := range rec.Spec.Labels {
		labels[k] = v
	}
	labels[LabelAccount] = id
	rec.Spec.Labels = labels
	err = p.cfg.save(name, rec)
	p.mu.Unlock()
	if err != nil {
		return false, err
	}
	p.loginStops(name, bot)
	if _, err := p.Stop(ctx, name, claudeSwitchGrace); err != nil {
		return false, err
	}

	return true, nil
}
