package v1alpha1

import (
	"errors"
	"slices"
	"time"
)

// The types of the egress gateway's events a report's usage carries (REP-14), as the gateway's release
// names them (garamsh/sluice ADR 0006).
const (
	UsageTypeLLMUsage = "sh.garam.sluice.llm.usage"
	UsageTypeLLMLimit = "sh.garam.sluice.llm.limit"
)

// The limits a limit event's data names (REP-14).
const (
	LimitRequestsPerMinute = "requestsPerMinute"
	LimitTokensPerDay      = "tokensPerDay"
)

// MaxUsagePerReport bounds the items of one report's usage (REP-14).
const MaxUsagePerReport = 1000

// UsageEvent is UsageEvent of openapi.yaml: one event of the cluster's egress gateway, with its workspace
// named as the Bot it runs (REP-14).
type UsageEvent struct {
	ID     string    `json:"id"`
	Source string    `json:"source"`
	Type   string    `json:"type"`
	Time   time.Time `json:"time"`
	Data   UsageData `json:"data"`
}

// UsageData is UsageData of openapi.yaml. A usage event carries the counts, a limit event Limit and
// RetryAfter.
type UsageData struct {
	DeclarationID string     `json:"declarationId"`
	Route         string     `json:"route"`
	Model         string     `json:"model"`
	Requests      int64      `json:"requests,omitempty"`
	InputTokens   int64      `json:"inputTokens,omitempty"`
	OutputTokens  int64      `json:"outputTokens,omitempty"`
	Refused       int64      `json:"refused,omitempty"`
	Limit         string     `json:"limit,omitempty"`
	RetryAfter    *time.Time `json:"retryAfter,omitempty"`
}

// ErrUsage is a report's usage a server refuses with 400 invalid_request (REP-14).
var ErrUsage = errors.New("REP-14: usage holds an item that does not check")

// CheckUsage answers the items of usage a server keeps: those of a type REP-14 names. It answers ErrUsage
// for more than MaxUsagePerReport items, an item missing id, source, type, time or data, or an item of a
// type REP-14 names whose data misses declarationId, route or model, carries a count below 0 or names a
// limit REP-14 does not. An item of another type is left out, as REP-14 has a server ignore it.
func CheckUsage(usage []UsageEvent) ([]UsageEvent, error) {
	if len(usage) > MaxUsagePerReport {
		return nil, ErrUsage
	}
	known := make([]UsageEvent, 0, len(usage))
	for _, e := range usage {
		if e.ID == "" || e.Source == "" || e.Type == "" || e.Time.IsZero() {
			return nil, ErrUsage
		}
		if e.Type != UsageTypeLLMUsage && e.Type != UsageTypeLLMLimit {
			continue
		}
		d := e.Data
		if d.DeclarationID == "" || d.Route == "" || d.Model == "" ||
			d.Requests < 0 || d.InputTokens < 0 || d.OutputTokens < 0 || d.Refused < 0 {
			return nil, ErrUsage
		}
		if e.Type == UsageTypeLLMLimit && !slices.Contains([]string{LimitRequestsPerMinute, LimitTokensPerDay}, d.Limit) {
			return nil, ErrUsage
		}
		known = append(known, e)
	}
	return known, nil
}
