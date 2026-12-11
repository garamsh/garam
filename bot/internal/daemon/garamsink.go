package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/toolproxy"
)

// garamSink is a Service as the sink of the garam-mode tools its owner's client serves (ADR 0061
// decision 3, DMN-9).
type garamSink struct {
	svc Service
}

// NewGaramSink returns svc as the sink toolproxy.Garam hands a Bot's calls to. A bot is svc's only
// where its name is a Bot svc assigns and its uid is the one svc gave that Bot over interface 7, so a
// tool token of a deleted Bot reaches nothing of a later Bot of the same name.
func NewGaramSink(svc Service) toolproxy.Sink {
	return garamSink{svc: svc}
}

func (g garamSink) GaramTools(_ context.Context, bot toolproxy.Bot, tool string) ([]v1alpha1.Tool, error) {
	if err := g.held(bot); err != nil {
		return nil, err
	}
	list, err := g.svc.Tools(bot.Name, tool)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrToolNotDeclared) {
		return nil, fmt.Errorf("%w: %v", toolproxy.ErrUnknown, err)
	}
	return list, err
}

func (g garamSink) CallGaramTool(ctx context.Context, bot toolproxy.Bot, tool, name string, arguments json.RawMessage) (v1alpha1.ToolAnswer, error) {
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
func (g garamSink) held(bot toolproxy.Bot) error {
	assigned, ok, err := g.svc.AccessBot(bot.Name)
	switch {
	case err != nil:
		return err
	case !ok || assigned.UID != bot.UID:
		return fmt.Errorf("%w: the place assigns no Bot %s of that uid", toolproxy.ErrUnknown, bot.Name)
	}
	return nil
}
