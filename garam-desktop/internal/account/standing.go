package account

import (
	"context"
	"encoding/json"
	"slices"

	platformsdk "github.com/garamsh/garam/lib/platform-sdk-go"
)

// The reasons a judgement holds that standings reads or gives, as
// interface 1's STA-2 and ADR-0197 name them.
const (
	reasonNotReported  = "NotReported"
	reasonNotFromGaram = "NotFromGaram"
	reasonBotInvalid   = "BotInvalid"
	reasonStarting     = "Starting"
	reasonFailed       = "Failed"
	// reasonRunning is a bot whose cluster says only that it runs.
	reasonRunning = "Running"
)

// standings adds to garam's judgement of a bot what its cluster made of
// the setup now declared, as the console does. It reads each place's
// report and declarations once, and only for a bot garam does not say
// can take a message. Where a read it needs is refused or unanswered,
// the judgement stands alone.
type standings struct {
	api *platformsdk.ClientWithResponses
	org string

	// places are the organization's, by the instance's GRN, nil until
	// they are read.
	places map[string]Place
	setups map[string]*placedSetups
}

func newStandings(api *platformsdk.ClientWithResponses, org string) *standings {
	return &standings{api: api, org: org, setups: map[string]*placedSetups{}}
}

// placedSetups is what one place last reported of what is declared on
// it.
type placedSetups struct {
	// declared is the generation now declared, by declaration.
	declared map[string]int64
	outcomes []platformsdk.DeclarationOutcome
	running  map[string]runningCondition
}

type runningCondition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason"`
	ObservedGeneration int64  `json:"observedGeneration"`
}

// of is how the bot declared as id on instance stands, garam's judgement
// being status and reason. A setup the place refused leads, since
// nothing it reports of the bot is of that setup. Where garam has no
// word of a setup the place applied, the bot's Running condition says
// what it is doing.
func (s *standings) of(ctx context.Context, instance, id string, status Status, reason string) (Status, string) {
	if status == StatusTrue {
		return status, reason
	}
	setups := s.at(ctx, instance)
	if setups == nil {
		return status, reason
	}
	generation, declared := setups.declared[id]
	if !declared {
		return status, reason
	}
	applied := false
	for _, o := range setups.outcomes {
		if o.Id != id || o.Generation != generation {
			continue
		}
		if o.Outcome != platformsdk.Applied {
			return StatusFalse, reasonBotInvalid
		}
		applied = true
	}
	running, reported := setups.running[id]
	if !applied || reason != reasonNotReported || !reported {
		return status, reason
	}
	switch {
	case running.Status == string(StatusTrue):
		return StatusTrue, reasonRunning
	case running.Reason == reasonBotInvalid, running.Reason == reasonNotFromGaram:
		return StatusFalse, running.Reason
	case running.Reason == reasonStarting, running.Reason == "WaitingForControllerTrust":
		return StatusFalse, reasonStarting
	}
	return StatusFalse, reasonFailed
}

// at reads what the place of instance reported, nil where it cannot be
// told.
func (s *standings) at(ctx context.Context, instance string) *placedSetups {
	if s.places == nil {
		s.places = map[string]Place{}
		places, err := orgPlaces(ctx, s.api, s.org)
		if err != nil {
			return nil
		}
		for _, p := range places {
			s.places[p.GRN] = p
		}
	}
	place, known := s.places[instance]
	if !known {
		return nil
	}
	setups, read := s.setups[instance]
	if !read {
		setups = s.read(ctx, place)
		s.setups[instance] = setups
	}
	return setups
}

func (s *standings) read(ctx context.Context, p Place) *placedSetups {
	report, err := s.api.GetInstanceReportWithResponse(ctx, p.Org, p.Installation, p.Instance)
	if err != nil || report.JSON200 == nil || report.JSON200.Report == nil {
		return nil
	}
	declared, err := s.api.ListInstanceDeclarationsWithResponse(ctx, p.Org, p.Installation, p.Instance)
	if err != nil || declared.JSON200 == nil {
		return nil
	}
	setups := &placedSetups{
		declared: map[string]int64{},
		outcomes: report.JSON200.Report.Declarations,
		running:  map[string]runningCondition{},
	}
	for _, d := range declared.JSON200.Declarations {
		setups.declared[d.Id] = d.Generation
	}
	for _, o := range report.JSON200.Report.Objects {
		if o.Kind != platformsdk.ReportedObjectKindBot || o.Owner != platformsdk.ReportedObjectOwnerGaram || o.DeclarationId == nil {
			continue
		}
		if running, ok := runningOf(o); ok {
			setups.running[*o.DeclarationId] = running
		}
	}
	return setups
}

// runningOf is the Running condition of o where it is of o's generation.
// A status is kept as its cluster wrote it, so one of another shape says
// nothing.
func runningOf(o platformsdk.ReportedObject) (runningCondition, bool) {
	var status struct {
		Conditions []json.RawMessage `json:"conditions"`
	}
	if json.Unmarshal(o.Status, &status) != nil {
		return runningCondition{}, false
	}
	for _, raw := range status.Conditions {
		var c runningCondition
		if json.Unmarshal(raw, &c) == nil && c.Type == "Running" && c.ObservedGeneration == o.Generation &&
			slices.Contains([]Status{StatusTrue, StatusFalse}, Status(c.Status)) {
			return c, true
		}
	}
	return runningCondition{}, false
}
