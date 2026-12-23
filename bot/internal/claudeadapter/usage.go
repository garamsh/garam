package claudeadapter

import (
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

// usageLine is the type of the line in which Claude Code says how its account stands to its usage limits,
// as its provider's answers say it.
const usageLine = "rate_limit_event"

// rateLimitRejected is the status of a limit that is reached.
const rateLimitRejected = "rejected"

// rateLimit is what such a line holds, in the shape of Claude Code 2.1.354. Its own members are of the one
// limit it warns of or was refused over, and Windows, where it is there, are of every limit it knows.
type rateLimit struct {
	limitWindow
	Type string `json:"rateLimitType"`
	// Overage is true where the account goes on past the limit, on credits.
	Overage bool                   `json:"isUsingOverage"`
	Windows map[string]limitWindow `json:"unifiedWindows"`
}

// limitWindow is one limit: Utilization is the used part of 1, and ResetsAt a Unix time in seconds.
type limitWindow struct {
	Status      string   `json:"status"`
	Utilization *float64 `json:"utilization"`
	ResetsAt    int64    `json:"resetsAt"`
}

// usageWindows are the limits that are reported, by Claude Code's names, in the order they are reported.
// Another, such as one of a single model, is not of the whole account.
var usageWindows = []struct{ theirs, ours string }{
	{"five_hour", v1alpha1.UsageFiveHour},
	{"seven_day", v1alpha1.UsageWeek},
}

// usage is what the line says as the interface reports it, nil where it says nothing, last being what was
// said before it. The account is refused where one of its own limits is what the line refuses over: a limit
// of one model leaves the others, and what was said of the account stays.
func (r rateLimit) usage(last *v1alpha1.Usage) *v1alpha1.Usage {
	out := &v1alpha1.Usage{Limits: []v1alpha1.UsageLimit{}}
	refused := r.Status == rateLimitRejected && !r.Overage
	var resumes *time.Time
	for _, w := range usageWindows {
		one, ok := r.Windows[w.theirs]
		own := r.Type == w.theirs
		if !ok && own {
			one, ok = r.limitWindow, true
		}
		if !ok {
			continue
		}
		limit := v1alpha1.UsageLimit{
			Window: w.ours, Percent: percent(one.Utilization), Limited: one.Status == rateLimitRejected || own && r.Status == rateLimitRejected, ResetsAt: unix(one.ResetsAt),
		}
		if own && limit.ResetsAt == nil {
			limit.ResetsAt = unix(r.ResetsAt)
		}
		out.Limits = append(out.Limits, limit)
		if refused && limit.Limited {
			out.Refused = true
			if at := limit.ResetsAt; at != nil && (resumes == nil || at.After(*resumes)) {
				resumes = at
			}
		}
	}
	wasRefused := last != nil && last.Refused
	switch {
	case out.Refused:
		out.ResumesAt = resumes
	case r.Status == rateLimitRejected && wasRefused && !r.Overage:
		out.Refused, out.ResumesAt = true, last.ResumesAt
	}
	if len(out.Limits) == 0 && out.Refused == wasRefused {
		return nil
	}

	return out
}

// percent is the used part of 1 in percent, at most all of it, and nil for none or one that is no part.
func percent(part *float64) *float64 {
	if part == nil || *part < 0 {
		return nil
	}
	of := min(*part*100, 100)

	return &of
}

// maxUnix is the end of the year 9999, past which a time has no RFC 3339 form.
const maxUnix = 253402300799

// unix is the time of a Unix time in seconds, nil where there is none.
func unix(seconds int64) *time.Time {
	if seconds <= 0 || seconds > maxUnix {
		return nil
	}
	at := time.Unix(seconds, 0).UTC()

	return &at
}
