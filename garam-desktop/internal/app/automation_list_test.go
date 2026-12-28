package app_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

type listedAutomations struct {
	automation.Service
	all []automation.Resource
}

func (l listedAutomations) List(context.Context) ([]automation.Resource, error) { return l.all, nil }

type listedBots struct {
	participant.Service
	all []participant.Participant
}

func (l listedBots) List(context.Context) ([]participant.Participant, error) { return l.all, nil }

// talking is the switches and waits of bots: off and unwoken by name.
type talking struct {
	message.Service
	stopped bool
}

func (s *talking) StopSwitch(context.Context) (message.StopSwitch, error) {
	return message.StopSwitch{On: s.stopped}, nil
}

func (s *talking) WakesFromBots(_ context.Context, bot string) (bool, error) {
	return bot != "noor", nil
}

func (s *talking) CanWake(_ context.Context, bot string) (bool, error) { return bot != "kai", nil }

func (s *talking) HeldWaits(context.Context) ([]message.Wait, error) {
	return []message.Wait{{ID: "w1", Bot: "mira"}}, nil
}

func TestAutomationRows_PutsWhatStartsABotInOneList(t *testing.T) {
	day := automation.Schedule{Every: automation.EveryDay, At: "09:00"}
	of := func(id string, spec automation.Spec, status automation.Status) automation.Resource {
		spec.Bot = "mira"
		return automation.Resource{ID: id, Spec: spec, Status: status}
	}
	bots := &talking{}
	s := app.NewAutomationListService(app.Hub{
		Automations: listedAutomations{all: []automation.Resource{
			of("t", automation.Spec{Schedule: &day, On: true}, automation.Status{}),
			of("f", automation.Spec{Schedule: &day, On: true}, automation.Status{Error: "no"}),
			of("r", automation.Spec{Webhook: true}, automation.Status{}),
			of("g", automation.Spec{GitHub: &automation.GitHubEvent{}, On: true}, automation.Status{}),
		}},
		Participants: listedBots{all: []participant.Participant{
			{ID: "mira", Kind: participant.KindBot}, {ID: "noor", Kind: participant.KindBot},
			{ID: "kai", Kind: participant.KindBot}, {ID: "owner"},
		}},
		Messages: bots,
	})
	states := func() []string {
		rows, err := s.AutomationRows(t.Context())
		require.NoError(t, err)
		var got []string
		for _, r := range rows {
			got = append(got, r.Kind+" "+r.Bot+" "+r.State)
		}
		return got
	}

	assert.Equal(t, []string{
		"time mira on", "time mira failed", "request mira off", "github mira waiting",
		"message mira on", "message noor off", "message kai held", "wait mira waiting",
	}, states())

	bots.stopped = true
	assert.Equal(t, []string{
		"time mira stopped", "time mira stopped", "request mira off", "github mira stopped",
		"message mira stopped", "message noor off", "message kai stopped", "wait mira stopped",
	}, states())
}

type listedTools struct{}

func (listedTools) Lists(context.Context) (bottool.Lists, error) { return bottool.Lists{}, nil }

// What every automation may use, and what an output allows, is not
// offered as a tool to pick.
func TestAutomationTools_OffersWhatThereIsToPick(t *testing.T) {
	s := app.NewAutomationListService(app.Hub{Lister: listedTools{}})

	got, err := s.AutomationTools(t.Context(), "mira")

	require.NoError(t, err)
	require.NotEmpty(t, got)
	outputs := automation.Allow{Outputs: []string{"chat", "mail", "document", "todo"}}
	for _, tool := range got {
		assert.NotEqual(t, hubtool.NameWork, tool.Name)
		assert.False(t, outputs.Permits(tool.Name), tool.Name)
	}
}

// No bot turns on what wakes it, widens who does, or reaches the list:
// the tools are given none of the ways.
func TestBotTools_HaveNoWayToWhatOnlyTheOwnerSets(t *testing.T) {
	messages := reflect.TypeFor[bottool.Messages]()
	for _, name := range []string{"SetWakesFromBots", "SetStopSwitch", "HeldWaits", "DropWait"} {
		_, has := messages.MethodByName(name)
		assert.False(t, has, name)
	}
}
