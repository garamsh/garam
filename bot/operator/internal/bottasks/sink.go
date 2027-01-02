package bottasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

var (
	_ toolproxy.Sink       = (*Service)(nil)
	_ toolproxy.Instructed = (*Service)(nil)
	_ toolproxy.Explaining = (*Service)(nil)
)

// offered is the tools the entry serves every Bot, the one place they are listed.
func offered() []daemon.Tool {
	listed := slices.Concat(tasktool.Tools(), hubtool.Tools(), []hubtool.Tool{askTool})
	tools := make([]daemon.Tool, 0, len(listed))
	for _, t := range listed {
		tools = append(tools, served(t))
	}
	return tools
}

// served is t as the surface lists it.
func served(t hubtool.Tool) daemon.Tool {
	return daemon.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema}
}

// ControllerTools implements toolproxy.Sink.
func (s *Service) ControllerTools(ctx context.Context, bot toolproxy.Bot, tool string) ([]daemon.Tool, error) {
	held, err := s.held(ctx, bot, tool)
	if err != nil {
		return nil, err
	}
	return offeredWith(s.connections(ctx, bot, held)), nil
}

// ControllerInstructions implements toolproxy.Instructed: who the Bot is, as garam names it now.
func (s *Service) ControllerInstructions(ctx context.Context, bot toolproxy.Bot, tool string) (string, error) {
	held, err := s.held(ctx, bot, tool)
	if err != nil {
		return "", err
	}
	had := s.connections(ctx, bot, held)
	listed := offeredWith(had)
	names := make([]string, 0, len(listed))
	for _, t := range listed {
		names = append(names, t.Name)
	}
	var notes []string
	if had.unread {
		notes = append(notes, unreadNote)
	}
	return tasktool.Instructions(tasktool.Identity{
		Name: held.Name, Role: held.Role, Organization: held.Organization,
		// A declared bot is its organization's (garam root ADR-0374).
		Owner: held.Organization, RunsOn: tasktool.BotCluster(held.Cluster),
	}, names, notes...), nil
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
) (said daemon.ToolAnswer, err error) {
	defer func() {
		if !errors.Is(err, toolproxy.ErrUnknownTool) {
			s.logCall(ctx, bot, name, arguments, err != nil || said.IsError)
		}
	}()
	own := tasktool.Is(name) || hubtool.Is(name) || hubtool.IsAsk(name)
	if !own {
		var cancel context.CancelFunc
		ctx, cancel = s.inTime(ctx)
		defer cancel()
	}
	held, err := s.held(ctx, bot, tool)
	if err != nil {
		return daemon.ToolAnswer{}, err
	}
	run, way := toolproxy.CallRun(ctx)
	var connection hubtool.ConnectionTool
	if !own && (name != hubtool.ReadConnectionCall || run == "") {
		had := s.connections(ctx, bot, held)
		found := false
		switch connection, found = had.tool(name); {
		case !found && had.unread:
			return answer(hubtool.Answer{Text: errUnread.Error()}, true)
		case !found:
			return daemon.ToolAnswer{}, toolproxy.ErrUnknownTool
		}
	}
	if !own && run != "" && !s.cfg.Stands(ctx, bot.UID, run) {
		return answer(hubtool.Answer{Text: hubtool.ErrRunOver.Error()}, true)
	}
	s.called(ctx, bot, held.GRN)
	tasks, err := s.as(held.GRN, run, way)
	if err != nil {
		return daemon.ToolAnswer{}, err
	}
	tasks.takeRead(ctx, name, arguments)
	var (
		got    hubtool.Answer
		failed bool
	)
	switch {
	case connection.Name != "":
		got, failed, err = tasks.callConnection(ctx, connection, arguments)
	case name == hubtool.ReadConnectionCall:
		got, failed, err = tasks.readConnection(ctx, arguments)
	case tasktool.Is(name):
		got.Text, err = tasktool.Call(ctx, tasks, name, arguments)
	default:
		got, err = hubtool.Call(ctx, tasks.place(bot.Name), name, arguments)
	}
	if err != nil {
		return answer(hubtool.Answer{Text: err.Error()}, true)
	}
	return answer(got, failed)
}

// ExplainUnlisted implements toolproxy.Explaining: while the tools of a run's connections cannot be read, no name is
// told as unknown.
func (s *Service) ExplainUnlisted(ctx context.Context, bot toolproxy.Bot, tool, _ string) (daemon.ToolAnswer, bool) {
	held, err := s.held(ctx, bot, tool)
	if err != nil || !s.connections(ctx, bot, held).unread {
		return daemon.ToolAnswer{}, false
	}
	said, err := answer(hubtool.Answer{Text: errUnread.Error()}, true)
	return said, err == nil
}

// logCall says that bot called the tool name and how it ended. Of the arguments it says nothing, but
// that garam's own skill was the one read.
func (s *Service) logCall(ctx context.Context, bot toolproxy.Bot, name string, arguments json.RawMessage, refused bool) {
	result := "done"
	if refused {
		result = "refused"
	}
	said := []any{"tool", name, "bot", bot.Name, "namespace", bot.Namespace, "result", result}
	var read struct {
		Skill string `json:"skill"`
	}
	if name == tasktool.ReadSkill && json.Unmarshal(arguments, &read) == nil &&
		strings.TrimSpace(read.Skill) == tasktool.GaramSkill {
		said = append(said, "skill", tasktool.GaramSkill)
	}
	s.cfg.Log.InfoContext(ctx, "a garam tool was called", said...)
}

// answer is said as a tool's answer.
func answer(said hubtool.Answer, isError bool) (daemon.ToolAnswer, error) {
	block, err := json.Marshal(map[string]string{"type": "text", "text": said.Text})
	if err != nil {
		return daemon.ToolAnswer{}, fmt.Errorf("write the tool's answer: %w", err)
	}
	return daemon.ToolAnswer{Content: []json.RawMessage{block}, StructuredContent: said.Structured, IsError: isError}, nil
}
