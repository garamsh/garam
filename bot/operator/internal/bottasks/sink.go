package bottasks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

var _ toolproxy.Sink = (*Service)(nil)

// offered is the tools the entry serves, the one place they are listed.
func offered() []daemon.Tool {
	listed := slices.Concat(tasktool.Tools(), hubtool.Tools())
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

// held is the Bot the token's bot still is: the same object, declaring the entry, applied from a
// declaration held now.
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
	if !tasktool.Is(name) && !hubtool.Is(name) {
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
	var said hubtool.Answer
	if tasktool.Is(name) {
		said.Text, err = tasktool.Call(ctx, tasks, name, arguments)
	} else {
		said, err = hubtool.Call(ctx, tasks.place(bot.Name), name, arguments)
	}
	if err != nil {
		return answer(hubtool.Answer{Text: err.Error()}, true)
	}
	return answer(said, false)
}

// answer is said as a tool's answer.
func answer(said hubtool.Answer, isError bool) (daemon.ToolAnswer, error) {
	block, err := json.Marshal(map[string]string{"type": "text", "text": said.Text})
	if err != nil {
		return daemon.ToolAnswer{}, fmt.Errorf("write the tool's answer: %w", err)
	}
	return daemon.ToolAnswer{Content: []json.RawMessage{block}, StructuredContent: said.Structured, IsError: isError}, nil
}
