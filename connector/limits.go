package connector

import (
	"bytes"
	"encoding/json"
	"io"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/grn"
)

// EnvLimitsFile names the file holding the default cluster's plans.
const EnvLimitsFile = "GARAM_CONNECTOR_LIMITS_FILE"

// Plan is what one plan gives an organization on the default cluster
// (ADR-0247 decision 1). No value of one is in code: they are read from
// the limits file.
type Plan struct {
	// ConcurrentBots is how many Bot objects the organization's
	// namespace admits at once.
	ConcurrentBots int64 `json:"concurrentBots"`
	// CPU, Memory and Disk are the size of the machine each bot gets,
	// as Kubernetes quantities.
	CPU    resource.Quantity `json:"cpu"`
	Memory resource.Quantity `json:"memory"`
	Disk   resource.Quantity `json:"disk"`
}

// Limits is the default cluster's plans and who holds which.
type Limits struct {
	// WorkspaceProvider names the workspace provider whose machine
	// hosts each bot's process.
	WorkspaceProvider string `json:"workspaceProvider"`
	// DefaultPlan names the plan an organization with no entry in
	// Organizations holds.
	DefaultPlan string `json:"defaultPlan"`
	// Plans are the plans, by name.
	Plans map[string]Plan `json:"plans"`
	// Organizations names the plan of an organization, by its GRN.
	Organizations map[string]string `json:"organizations,omitempty"`
}

// PlanOf answers the plan the organization holds.
func (l Limits) PlanOf(org string) Plan {
	name := l.DefaultPlan
	// ParseLimits keys Organizations by the canonical form alone.
	if canonical, err := grn.CanonicalOrganization(org); err == nil {
		if held, ok := l.Organizations[canonical]; ok {
			name = held
		}
	}
	return l.Plans[name]
}

// ParseLimits reads and checks the limits file's content.
func ParseLimits(content io.Reader) (Limits, error) {
	var limits Limits
	decoder := json.NewDecoder(content)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&limits); err != nil {
		return Limits{}, invalid(EnvLimitsFile + " is not the limits: " + err.Error())
	}
	if decoder.More() {
		return Limits{}, invalid(EnvLimitsFile + " holds more than one document")
	}
	if limits.WorkspaceProvider == "" {
		return Limits{}, invalid("limits: workspaceProvider is missing")
	}
	check := func(name string) error {
		plan, ok := limits.Plans[name]
		switch {
		case !ok:
			return invalid("limits: the plan " + name + " is not defined")
		case plan.ConcurrentBots < 1:
			return invalid("limits: the plan " + name + " admits no bot")
		case plan.CPU.Sign() <= 0 || plan.Memory.Sign() <= 0 || plan.Disk.Sign() <= 0:
			return invalid("limits: the plan " + name +
				" gives a machine no cpu, memory or disk")
		}
		return nil
	}
	if err := check(limits.DefaultPlan); err != nil {
		return Limits{}, err
	}
	// Each organization is keyed in its canonical form, whichever form
	// the file wrote, and two keys of one organization are refused.
	keyed := make(map[string]string, len(limits.Organizations))
	for org, name := range limits.Organizations {
		if err := check(name); err != nil {
			return Limits{}, errorx.Wrap(err, "organization "+org)
		}
		canonical, err := grn.CanonicalOrganization(org)
		if err != nil {
			return Limits{}, invalid("limits: " + org + " names no organization")
		}
		if _, dup := keyed[canonical]; dup {
			return Limits{}, invalid("limits: more than one key names the organization " + canonical)
		}
		keyed[canonical] = name
	}
	if limits.Organizations != nil {
		limits.Organizations = keyed
	}
	return limits, nil
}

// LoadLimits reads the limits file at path with read.
func LoadLimits(path string, read func(string) ([]byte, error)) (Limits, error) {
	content, err := read(path)
	if err != nil {
		return Limits{}, errorx.Wrap(err, "read the limits file",
			errorx.KindInvalidArgument)
	}
	return ParseLimits(bytes.NewReader(content))
}
