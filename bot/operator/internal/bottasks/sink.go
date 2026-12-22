package bottasks

import (
	"context"
	"encoding/json"
	"fmt"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

var (
	_ toolproxy.Sink       = (*Service)(nil)
	_ toolproxy.Instructed = (*Service)(nil)
)

// offered is the tools the entry serves, the one place they are listed.
func offered() []daemon.Tool {
	listed := tasktool.Tools()
	tools := make([]daemon.Tool, 0, len(listed))
	for _, t := range listed {
		tools = append(tools, daemon.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema})
	}
	return tools
}

// ControllerTools implements toolproxy.Sink.
func (s *Service) ControllerTools(ctx context.Context, bot toolproxy.Bot, tool string) ([]daemon.Tool, error) {
	if _, err := s.held(ctx, bot, tool); err != nil {
		return nil, err
	}
	return offered(), nil
}

// ControllerInstructions implements toolproxy.Instructed: who the Bot is, as garam names it now.
func (s *Service) ControllerInstructions(ctx context.Context, bot toolproxy.Bot, tool string) (string, error) {
	held, err := s.held(ctx, bot, tool)
	if err != nil {
		return "", err
	}
	listed := offered()
	names := make([]string, 0, len(listed))
	for _, t := range listed {
		names = append(names, t.Name)
	}
	return tasktool.Instructions(tasktool.Identity{
		Name: held.Name, Role: held.Role, Organization: held.Organization,
		// A declared bot is its organization's (garam root ADR-0374).
		Owner: held.Organization, RunsOn: tasktool.BotCluster(held.Cluster),
	}, names), nil
}

// held is the Bot the token's bot still is: the same object, applied from a declaration held now.
func (s *Service) held(ctx context.Context, bot toolproxy.Bot, tool string) (Bot, error) {
	if tool != Tool {
		return Bot{}, toolproxy.ErrUnknown
	}
	held, ok, err := s.cfg.Bots.Bot(ctx, bot)
	if err != nil {
		return Bot{}, fmt.Errorf("read the Bot: %w", err)
	}
	if !ok {
		return Bot{}, toolproxy.ErrUnknown
	}
	return held, nil
}

// CallControllerTool implements toolproxy.Sink. The call acts as the Bot bot names and as no other: no
// argument names who calls.
func (s *Service) CallControllerTool(
	ctx context.Context, bot toolproxy.Bot, tool, name string, arguments json.RawMessage,
) (daemon.ToolAnswer, error) {
	if !tasktool.Is(name) {
		return daemon.ToolAnswer{}, toolproxy.ErrUnknownTool
	}
	held, err := s.held(ctx, bot, tool)
	if err != nil {
		return daemon.ToolAnswer{}, err
	}
	tasks, err := s.as(held.GRN)
	if err != nil {
		return daemon.ToolAnswer{}, err
	}
	text, err := tasktool.Call(ctx, tasks, name, arguments)
	if err != nil {
		return answer(err.Error(), true)
	}
	return answer(text, false)
}

// answer is text as a tool's answer.
func answer(text string, isError bool) (daemon.ToolAnswer, error) {
	block, err := json.Marshal(map[string]string{"type": "text", "text": text})
	if err != nil {
		return daemon.ToolAnswer{}, fmt.Errorf("write the tool's answer: %w", err)
	}
	return daemon.ToolAnswer{Content: []json.RawMessage{block}, IsError: isError}, nil
}
