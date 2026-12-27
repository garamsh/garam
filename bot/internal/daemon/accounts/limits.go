package accounts

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cause is why an engine's turn failed, as far as it says: the account reached its usage limit, or
// its provider refused its login.
type Cause string

// The causes a failed turn's text can be classified as.
const (
	// CauseNone is a failure that names no account problem.
	CauseNone Cause = ""
	// CauseUsageLimit is an account that reached its usage limit.
	CauseUsageLimit Cause = "usageLimit"
	// CauseUnauthorized is a login its provider refused.
	CauseUnauthorized Cause = "unauthorized"
)

// DefaultRest is how long an account rests where the engine's text names no reset: long enough not to
// be tried on every task, short enough to be tried again within the usual window of a limit.
const DefaultRest = time.Hour

// MaxRest is the longest such rest: each one that follows another with no task done between is twice as
// long, up to this.
const MaxRest = 24 * time.Hour

// restForgotten is how long after its end a rest of no named end still doubles the next.
const restForgotten = 24 * time.Hour

// maxScanned is how much of a failed turn's text is read: the end of it, where an engine puts its
// last error.
const maxScanned = 8 << 10

// Verdict is the classification of a failed turn's text.
type Verdict struct {
	Cause Cause
	// ResumesAt is when a usage limit is lifted, where the text names it, no later than the limit's window
	// is long; the zero time where it does not.
	ResumesAt time.Time
	// Model names the models a usage limit is of, as isOf reads it, empty for one of the account.
	Model string
}

// matcher is what one engine says. The wording is the engine's own and changes with it: each is
// written from the engine's documented messages and fixtured in limits_test.go, not recorded from a
// live account, and checked on a real account at the final run (verify-on-pc).
//
// A pattern matches the shape an engine writes an error in, never free text: a line that begins with
// the engine's own sentence (after an error label), or a member of a JSON `error` object. A task that
// prints "401 Unauthorized" or "too many requests" from the program it ran, or a Bot that writes about
// a usage limit, is not an account's failure, and the daemon must not rest or expire an account for it.
type matcher struct {
	limit        *regexp.Regexp
	unauthorized *regexp.Regexp
}

const (
	// line is the start of an engine's own error line: an optional bullet or label.
	line = `(?im)^[ \t]*(?:[■✗•*-][ \t]*)?(?:(?:api )?error:?[ \t]*)?`
	// jsonError is a member of an `error` object of a JSON body, its value one of the quoted names.
	jsonError = `(?is)"error"\s*:\s*\{[^{}]*"(?:type|code)"\s*:\s*"(?:`
)

var matchers = map[string]matcher{
	"claude-code": {
		limit:        regexp.MustCompile(line + `(?:claude(?: ai)? usage limit reached|you(?:'|’)ve hit your (?:(?:usage|5-hour|session|weekly|opus|sonnet) )?limit\b|(?:5-hour|weekly|session|opus|sonnet) limit reached)`),
		unauthorized: regexp.MustCompile(line + `(?:401\b|invalid api key|oauth token has (?:expired|been revoked)|please run /login)|` + jsonError + `authentication_error)"`),
	},
	"codex": {
		limit:        regexp.MustCompile(line + `(?:you(?:'|’)ve hit your usage limit|usage limit has been reached)|` + jsonError + `usage_limit_reached)"`),
		unauthorized: regexp.MustCompile(line + `(?:401\b|unexpected status 401|your access token could not be refreshed|your refresh token (?:was|has been) (?:already used|revoked|expired))|` + jsonError + `token_expired|invalid_grant)"`),
	},
	"opencode": {
		limit:        regexp.MustCompile(line + `usage limit (?:has been )?reached|` + jsonError + `usage_limit_reached)"`),
		unauthorized: regexp.MustCompile(line + `(?:401\b|invalid_grant\b|token_expired\b)|` + jsonError + `authentication_error|invalid_grant|token_expired|invalid_api_key)"`),
	},
}

var (
	// epochAfterBar is Claude Code's older form: "Claude AI usage limit reached|1760000000".
	epochAfterBar = regexp.MustCompile(`usage limit reached\|(\d{9,11})`)
	// fiveHourLimit is a limit that says it is of the five-hour window, which Claude Code calls a session's
	// too. Any other may be of the week.
	fiveHourLimit = regexp.MustCompile(`(?i)\b(?:5-hour|session) limit\b`)
	// modelLimit is a limit of one of the engine's models alone.
	modelLimit = regexp.MustCompile(`(?i)\b(opus|sonnet) limit\b`)
	// durationIn is "try again in 4 days 5 hours 3 minutes".
	durationIn   = regexp.MustCompile(`(?i)(?:try again|resets?) in ((?:\d+\s*(?:days?|d|hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\s*(?:and\s*)?)+)`)
	durationPart = regexp.MustCompile(`(?i)(\d+)\s*(days?|d|hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\b`)
	// clockAt is "resets 3pm", "resets at 3:45 PM", "try again at 3:45 PM", with the day where it is not the
	// next such time, "resets Dec 30, 9am" or "resets Jan 2, 2027, 9am", and the zone it is of where the engine names one: "resets 7:10pm
	// (Asia/Seoul)".
	clockAt = regexp.MustCompile(`(?i)(?:resets?|try again)(?: at| on)? (?:([a-z]{3,9}) (\d{1,2})(?:st|nd|rd|th)?(?:,? (\d{4}))?,?(?: at)? )?(\d{1,2})(?::(\d{2}))?\s*([ap]m)(?: \(([A-Za-z0-9_+/-]{1,64})\))?`)
	// dateAt is "try again at Dec 14th, 2026 3:45 PM".
	dateAt = regexp.MustCompile(`(?i)try again at ([A-Za-z]{3,9}) (\d{1,2})(?:st|nd|rd|th)?,? (\d{4}) (\d{1,2}):(\d{2})\s*([ap]m)`)
)

// emptyBalance is an engine saying that the key's balance is spent, in the shapes matcher's patterns
// take. It is no usage limit: no time brings it back.
var emptyBalance = regexp.MustCompile(line + `(?:your )?credit balance is too low|` + line + `quota exceeded\. check your plan and billing details|` +
	jsonError + `insufficient_quota|billing_error)"|` +
	`(?is)"error"\s*:\s*\{[^{}]*"message"\s*:\s*"your credit balance is too low`)

// EmptyBalance reports whether the end of a failed turn's text says that the key's balance is spent.
func EmptyBalance(text string) bool {
	if len(text) > maxScanned {
		text = text[len(text)-maxScanned:]
	}

	return emptyBalance.MatchString(text)
}

// Classify says what a failed turn's text of the harness's engine means for the account, and when a
// usage limit is lifted where it says. now is the time the failure was read, in the zone the engine
// wrote its clock times in (the daemon's). Only the end of text is read, and nothing of it is kept.
func Classify(harness, text string, now time.Time) Verdict {
	m, ok := matchers[harness]
	if !ok {
		return Verdict{}
	}
	if len(text) > maxScanned {
		text = text[len(text)-maxScanned:]
	}
	switch {
	case m.limit.MatchString(text):
		longest := now.Add(UnnamedWindow)
		if harness == "codex" {
			// Its words name the reset and not the window, which may be a month.
			longest = now.Add(WindowLength(WindowMonth))
		}
		if fiveHourLimit.MatchString(m.limit.FindString(text)) {
			longest = now.Add(WindowLength(WindowFiveHour))
		}
		at := resetOf(text, now)
		if at.After(longest) {
			at = longest
		}

		verdict := Verdict{Cause: CauseUsageLimit, ResumesAt: at}
		if of := modelLimit.FindStringSubmatch(m.limit.FindString(text)); of != nil {
			verdict.Model = strings.ToLower(of[1])
		}

		return verdict
	case m.unauthorized.MatchString(text):
		return Verdict{Cause: CauseUnauthorized}
	}

	return Verdict{}
}

// resetOf reads when a limit is lifted from the text, the zero time where it names none.
func resetOf(text string, now time.Time) time.Time {
	if m := epochAfterBar.FindStringSubmatch(text); m != nil {
		if sec, err := strconv.ParseInt(m[1], 10, 64); err == nil && time.Unix(sec, 0).After(now) {
			return time.Unix(sec, 0)
		}
	}
	if m := dateAt.FindStringSubmatch(text); m != nil {
		layout := "Jan 2 2006 3:04 PM"
		month := m[1]
		if len(month) > 3 {
			month = month[:3]
		}
		raw := strings.Join([]string{strings.Title(strings.ToLower(month)), m[2], m[3], m[4] + ":" + m[5], strings.ToUpper(m[6])}, " ") //nolint:staticcheck // ASCII month names
		if at, err := time.ParseInLocation(layout, raw, now.Location()); err == nil && at.After(now) {
			return at
		}
	}
	if m := durationIn.FindStringSubmatch(text); m != nil {
		var total time.Duration
		for _, part := range durationPart.FindAllStringSubmatch(m[1], -1) {
			n, _ := strconv.Atoi(part[1])
			switch strings.ToLower(part[2])[0] {
			case 'd':
				total += time.Duration(n) * 24 * time.Hour
			case 'h':
				total += time.Duration(n) * time.Hour
			case 'm':
				total += time.Duration(n) * time.Minute
			case 's':
				total += time.Duration(n) * time.Second
			}
		}
		if total > 0 {
			return now.Add(total)
		}
	}
	if m := clockAt.FindStringSubmatch(text); m != nil {
		hour, _ := strconv.Atoi(m[4])
		minute := 0
		if m[5] != "" {
			minute, _ = strconv.Atoi(m[5])
		}
		if hour >= 1 && hour <= 12 && minute < 60 {
			hour %= 12
			if strings.EqualFold(m[6], "pm") {
				hour += 12
			}
			if zone, err := time.LoadLocation(m[7]); m[7] != "" && err == nil {
				now = now.In(zone)
			}
			if m[1] != "" {
				return onDay(now, m[1], m[2], m[3], hour, minute)
			}
			at := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
			if !at.After(now) {
				at = at.AddDate(0, 0, 1)
			}
			return at
		}
	}

	return time.Time{}
}

// onDay is the time on the day of the month, the next one where the text names no year, and the zero time
// where that is no day a limit's window reaches, as a day that is past.
func onDay(now time.Time, month, day, year string, hour, minute int) time.Time {
	first, err := time.Parse("Jan 2", strings.ToUpper(month[:1])+strings.ToLower(month[1:3])+" "+day)
	if err != nil {
		return time.Time{}
	}
	years := []int{now.Year(), now.Year() + 1}
	if named, err := strconv.Atoi(year); err == nil {
		years = []int{named}
	}
	for _, y := range years {
		at := time.Date(y, first.Month(), first.Day(), hour, minute, 0, 0, now.Location())
		if at.After(now) && !at.After(now.Add(UnnamedWindow+24*time.Hour)) {
			return at
		}
	}

	return time.Time{}
}
