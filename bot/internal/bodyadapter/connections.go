package bodyadapter

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
)

// ComputerPlugin is the name the body's spec gives the plugin that works on the computer.
const ComputerPlugin = "computer"

// connectWithin is how long a turn waits for the spec's connections, and leftWithin for the turn
// before to be ended behind.
const (
	connectWithin = 30 * time.Second
	leftWithin    = 30 * time.Second
)

// toolServer is a connection of the spec other than the computer's.
type toolServer struct{ plugin, name string }

// errNotSaid is a task that was stopped before the body heard of it.
var errNotSaid = errors.New("stopped before the body was told")

// connect waits until the core says that every connection of the spec is there, since the core takes a
// spec before its plugins have joined their units, and a model call made meanwhile offers no tool of
// theirs. A turn does not go without the computer: refused then says so, with nothing told to the
// brain. It goes without a tool server, and waits for that one no more until it is back. notice says
// of a tool server that a turn goes without it, once, and that it is back.
func (s *session) connect(ctx context.Context) (refused, notice string, err error) {
	within := s.adapter.cfg.ConnectWithin
	deadline := time.Now().Add(within)
	for {
		var status *bodyv1.Status
		err := s.retry(ctx, time.Until(deadline), func(ctx context.Context) error {
			answer, err := s.adapter.cfg.Body.GetStatus(ctx, &bodyv1.GetStatusRequest{})
			status = answer.GetStatus()

			return err
		})
		if ctx.Err() != nil {
			return "", "", errNotSaid
		}
		if err != nil {
			return "", "", err
		}
		computer, answers, tools := s.adapter.missing(status)
		waited := slices.DeleteFunc(slices.Clone(tools), func(t toolServer) bool {
			_, ok := s.without[t.plugin]
			return ok
		})
		if !computer && !answers && len(waited) == 0 {
			return "", s.notice(tools, nil), nil
		}
		if time.Now().After(deadline) {
			s.adapter.cfg.Log.Warn("connections did not join the body", "computer", computer, "answers", answers, "tools", names(waited),
				"within", within, "plugins", status.GetPlugins(), "units", unjoined(status))
			switch {
			case computer:
				return fmt.Sprintf("the body's connection to the computer was not there within %s, so the turn was "+
					"not given to the model", within), "", nil
			case answers:
				return fmt.Sprintf("the body's part that takes the answers was not there within %s, so the turn was "+
					"not given to the model", within), "", nil
			}

			return "", s.notice(tools, waited), nil
		}
		select {
		case <-ctx.Done():
			return "", "", errNotSaid
		case <-s.adapter.hung:
			return "", "", errors.New(reasonHung)
		case <-time.After(again):
		}
	}
}

// notice takes note of the tool servers that are missing, of which gone were waited for in vain, and
// answers what the caller is to be told of the change.
func (s *session) notice(missing, gone []toolServer) string {
	var back []string
	for plugin, name := range s.without {
		if !slices.ContainsFunc(missing, func(t toolServer) bool { return t.plugin == plugin }) {
			back = append(back, name)
			delete(s.without, plugin)
		}
	}
	slices.Sort(back)
	var said []string
	if len(back) > 0 {
		said = append(said, fmt.Sprintf("The tool server %s is back.", strings.Join(back, ", ")))
	}
	if len(gone) > 0 {
		said = append(said, fmt.Sprintf("The bot goes without the tool server %s, which was not there within %s, "+
			"until it is back.", strings.Join(names(gone), ", "), s.adapter.cfg.ConnectWithin))
		if s.without == nil {
			s.without = map[string]string{}
		}
		for _, t := range gone {
			s.without[t.plugin] = t.name
		}
	}

	return strings.Join(said, " ")
}

func names(servers []toolServer) []string {
	var out []string
	for _, t := range servers {
		out = append(out, t.name)
	}

	return out
}

// missing is which of the spec's connections status does not have: whether the computer is one,
// whether the part that takes the answers (the spec's host.from) is one, and the tool servers. A
// connection is a part that does not remember. It is there once a unit of its name is registered.
// The computer also has to be reachable, since its unit stays registered while it is away.
func (a *Adapter) missing(status *bodyv1.Status) (computer, answers bool, tools []toolServer) {
	for _, plugin := range a.cfg.Spec.GetPlugins() {
		if plugin.GetRemembers() {
			continue
		}
		name := plugin.GetName()
		there := slices.ContainsFunc(status.GetUnits(), func(unit *bodyv1.UnitState) bool {
			if !unit.GetRegistered() || !unitOf(unit.GetUnit(), name) {
				return false
			}
			if name != ComputerPlugin {
				return true
			}
			for _, device := range unit.GetDevices() {
				if device.GetReachable() {
					return true
				}
			}

			return false
		})
		switch {
		case there:
		case name == ComputerPlugin:
			computer = true
		case name == a.cfg.Spec.GetHost().GetFrom():
			answers = true
		default:
			// A tool server's name ends its address (the place's spec).
			if url := plugin.GetSettings().GetFields()["url"].GetStringValue(); url != "" {
				name = path.Base(url)
			}
			tools = append(tools, toolServer{plugin: plugin.GetName(), name: name})
		}
	}

	return computer, answers, tools
}

// unitOf is whether unit is one of the part plugin, whose units the core names "<plugin>" or
// "<plugin>/<unit>".
func unitOf(unit, plugin string) bool {
	return unit == plugin || strings.HasPrefix(unit, plugin+"/")
}

// unjoined is why the core says units are not registered.
func unjoined(status *bodyv1.Status) []string {
	var why []string
	for _, unit := range status.GetUnits() {
		if !unit.GetRegistered() {
			why = append(why, unit.GetUnit()+": "+unit.GetReason())
		}
	}

	return why
}
