package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// controllerSink is a Service as the sink of the controller-mode tools its owner's client serves (ADR 0061
// decision 3, DMN-9).
type controllerSink struct {
	svc Service
}

// NewControllerSink returns svc as the sink toolproxy.Controller hands a Bot's calls to. A bot is svc's only
// where its name is a Bot svc assigns and its uid is the one svc gave that Bot over interface 7, so a
// tool token of a deleted Bot reaches nothing of a later Bot of the same name.
func NewControllerSink(svc Service) toolproxy.Sink {
	return controllerSink{svc: svc}
}

func (g controllerSink) ControllerTools(_ context.Context, bot toolproxy.Bot, tool string) ([]v1alpha1.Tool, error) {
	if err := g.held(bot); err != nil {
		return nil, err
	}
	list, err := g.svc.Tools(bot.Name, tool)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrToolNotDeclared) {
		return nil, fmt.Errorf("%w: %v", toolproxy.ErrUnknown, err)
	}
	return list, err
}

// ControllerInstructions implements toolproxy.Instructed with what the owner's client gave with the list
// (TOOLS-6).
func (g controllerSink) ControllerInstructions(_ context.Context, bot toolproxy.Bot, tool string) (string, error) {
	if err := g.held(bot); err != nil {
		return "", err
	}
	list, err := g.svc.ToolList(bot.Name, tool)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return list.Instructions, err
}

// AwaitTask implements toolproxy.Awaiting: a workspace that ran on since a daemon before may call sooner than
// its host reports the task in hand.
func (g controllerSink) AwaitTask(ctx context.Context, bot toolproxy.Bot) error {
	err := g.svc.AwaitTask(ctx, bot.Name)
	if errors.Is(err, ErrTooManyCalls) {
		return fmt.Errorf("%w: %v", toolproxy.ErrBusy, err)
	}
	return err
}

func (g controllerSink) CallControllerTool(ctx context.Context, bot toolproxy.Bot, tool, name string, arguments json.RawMessage) (v1alpha1.ToolAnswer, error) {
	if err := g.held(bot); err != nil {
		return v1alpha1.ToolAnswer{}, err
	}
	answer, err := g.svc.CallTool(ctx, bot.Name, tool, name, arguments)
	if errors.Is(err, ErrNotFound) {
		return v1alpha1.ToolAnswer{}, fmt.Errorf("%w: %v", toolproxy.ErrUnknown, err)
	}
	return answer, err
}

// held answers toolproxy.ErrUnknown unless bot is a Bot svc assigns, of the uid svc gave it.
func (g controllerSink) held(bot toolproxy.Bot) error {
	assigned, ok, err := g.svc.AccessBot(bot.Name)
	switch {
	case err != nil:
		return err
	case !ok || assigned.UID != bot.UID:
		return fmt.Errorf("%w: the place assigns no Bot %s of that uid", toolproxy.ErrUnknown, bot.Name)
	}
	return nil
}
