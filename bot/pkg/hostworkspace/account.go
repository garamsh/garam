package hostworkspace

import (
	"context"
	"errors"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// LabelBotName is the label that names the Bot a workspace is of.
const LabelBotName = "bot.garam.sh/bot-name"

// LabelAccount is the label of a workspace's spec that names the engine account the daemon chose for
// it, whose login folder it is shown (bot ADR 0109). A spec without it is given no login.
const LabelAccount = "bot.garam.sh/engine-account"

// LabelConfined is the label of a workspace's spec whose Bot is confined (interface 1's CONF-1): it
// reaches the engine's WorkHosts and what the spec's egress names, and no other host.
const LabelConfined = "bot.garam.sh/confined"

// LabelWorker is the label of a workspace's spec whose Bot works for another as a worker (interface 1's
// WORK-1): what waits for that other Bot has the CPUs before it.
const LabelWorker = "bot.garam.sh/worker"

// LabelEngineHosts is the label of a workspace's spec that reaches the Hosts of its engine's profile with no
// login: its model is the engine's own and needs none.
const LabelEngineHosts = "bot.garam.sh/engine-hosts"

// DefaultAccount is the account every engine with accounts has.
const DefaultAccount = "default"

// SwitchAccount moves the claude-code workspaces of the Bot bot to the Claude account id, so their
// next start binds that account's login folder. It answers how many workspaces it moved. Another engine has one
// account, and none to switch to.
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
// the login folder of id. It answers how many workspaces it moved.
func (p *Provider) switchClaude(ctx context.Context, bot, id string) (int, error) {
	if p.cfg.Logins == "" {
		return 0, nil
	}
	if _, err := p.accountFolder(ClaudeHarness, id); err != nil {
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
	// One whose label names no account runs on no login, and is given none here.
	if have == "" || p.engine(rec.Spec) != nil || rec.Spec.Labels[LabelBotName] != bot || have == id {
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
