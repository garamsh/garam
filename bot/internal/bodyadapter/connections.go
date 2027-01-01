package bodyadapter

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
)

// ComputerPlugin is the name the body's spec gives the plugin that works on the computer.
const ComputerPlugin = "computer"

// connectWithin is how long a turn waits for the spec's connections.
const connectWithin = 30 * time.Second

// errNotSaid is a task that was stopped before the body heard of it.
var errNotSaid = errors.New("stopped before the body was told")

// connect waits until the core says that every connection of the spec is there, since the core takes a
// spec before its plugins have joined their units, and a model call made meanwhile offers no tool of
// theirs. A turn does not go without the computer: refused then says so, with nothing told to the
// brain. It goes without a tool server, which notice then says.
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
		computer, tools := s.adapter.missing(status)
		if !computer && len(tools) == 0 {
			return "", "", nil
		}
		if time.Now().After(deadline) {
			s.adapter.cfg.Log.Warn("connections did not join the body", "computer", computer, "tools", tools,
				"within", within, "plugins", status.GetPlugins(), "units", unjoined(status))
			if computer {
				return fmt.Sprintf("the body's connection to the computer was not there within %s, so the turn was "+
					"not given to the model", within), "", nil
			}

			return "", fmt.Sprintf("This turn goes without the tool server %s, which was not there within %s.",
				strings.Join(tools, ", "), within), nil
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

// missing is which of the spec's connections status does not have: whether the computer is one, and the
// names of the tool servers. A connection is there once a unit of its name is registered. The computer
// also has to be reachable, since its unit stays registered while it is away.
func (a *Adapter) missing(status *bodyv1.Status) (computer bool, tools []string) {
	for _, plugin := range a.cfg.Spec.GetPlugins() {
		if plugin.GetConnection() == nil {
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
		default:
			// A tool server's name ends its address (the place's spec).
			if url := plugin.GetSettings().GetFields()["url"].GetStringValue(); url != "" {
				name = path.Base(url)
			}
			tools = append(tools, name)
		}
	}

	return computer, tools
}

// unitOf is whether unit is one of the connection plugin, which names its units after itself, as
// "<plugin>" or "<plugin>.<unit>".
func unitOf(unit, plugin string) bool {
	return unit == plugin || strings.HasPrefix(unit, plugin+".")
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
