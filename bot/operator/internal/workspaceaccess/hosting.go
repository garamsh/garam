package workspaceaccess

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

const (
	// defaultAvailabilityEvery is how often every Bot's Available condition is judged again, for a
	// process that ended or stopped reporting.
	defaultAvailabilityEvery = 10 * time.Second
	// reportGrace is how long a process that has sent this connector no report may take to: its host tries
	// again up to a minute apart after a connector that was away.
	reportGrace = 2 * time.Minute
	// judgeApart keeps two passes apart where reports change together.
	judgeApart = time.Second
	// maxReport bounds a report's body: a message of 1 KiB and the members around it.
	maxReport = 4 << 10
)

// The reasons of STA-2 the place gives itself (interface 9 REP-3).
const (
	reasonStarting     = "Starting"
	reasonStopped      = "Stopped"
	reasonUnresponsive = "Unresponsive"
	reasonQueued       = "Queued"
)

// report takes the availability of the Bot the credential names, and of no other: the name in the path
// selects nothing (REP-1, HOST-1, HOST-2).
func (s *service) report(r *http.Request, c caller) error {
	if name := r.PathValue("name"); name != c.bot.Name {
		return fmt.Errorf("%w: the report is of another bot than the credential's", errUnknownBot)
	}
	if len(r.URL.Query()) > 0 {
		return fmt.Errorf("%w: the call takes no query parameter", errInvalid)
	}
	var body hosting.Report
	// The decoder's words name a member the body holds, so they are not repeated.
	if err := decodeWhole(http.MaxBytesReader(nil, r.Body, maxReport), &body); err != nil {
		return fmt.Errorf("%w: the body is not a report", errInvalid)
	}
	if err := hosting.CheckReport(body); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	if body.Reason == botv1.ReasonNotFromGaram {
		// The manager's word alone, which it takes off a Bot it runs.
		return fmt.Errorf("%w: a process does not say garam did not declare it", errInvalid)
	}
	s.hosted.take(c, body, s.cfg.Now())
	return nil
}

// serveHosting is serve for interface 9, whose caller is a host and has no attachment.
func (s *service) serveHosting(name string, run func(*http.Request, caller) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := s.admit(r, s.hosting)
		if errors.Is(err, errUnknownBot) {
			err = fmt.Errorf("%w: %w", errUnknownHost, err)
		}
		if err == nil {
			err = run(r, c)
		}
		log := s.cfg.Log.With("call", name, "namespace", c.bot.Namespace, "bot", c.bot.Name)
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			log.Debug("hosting call answered")
			return
		}
		log.Info("hosting call refused", "outcome", s.refuseHosting(w, err), "error", err)
	})
}

// refuseHosting answers err as interface 9's status and code (T-3), and answers the status.
func (s *service) refuseHosting(w http.ResponseWriter, err error) int {
	status, code := outcome(w, err)
	named := hosting.Code(code)
	if errors.Is(err, errUnknownHost) {
		named = hosting.CodeUnknownHost
	}
	writeJSON(w, status, hosting.ErrorBody{Error: named, Description: describe(err, status)})
	return status
}

// hosted holds what each Bot's host last reported, in memory: a host reports again within reportGrace, so
// a connector that starts again learns it from the next one.
type hosted struct {
	// changed is signalled where a report says something new.
	changed chan struct{}

	mu     sync.Mutex
	latest map[Bot]heldReport
	seen   map[Bot]sighting
}

// heldReport is a Bot's latest report and the runtime container it came from, whose restart ends it.
type heldReport struct {
	uid, pod, container string
	report              hosting.Report
	at                  time.Time
}

// sighting is when this connector's passes, which begin as it serves, first saw what runs a Bot now. It
// is of this connector's clock alone, since a container's start is of its node's.
type sighting struct {
	uid, pod, container string
	at                  time.Time
	// first is whether no pass had seen the Bot before, so its process may be older than the connector.
	first bool
}

func newHosted() *hosted {
	return &hosted{changed: make(chan struct{}, 1), latest: map[Bot]heldReport{}, seen: map[Bot]sighting{}}
}

// see answers the sighting of what runs host now, which begins at now where a pass sees it first.
func (h *hosted) see(host Host, now time.Time) sighting {
	h.mu.Lock()
	defer h.mu.Unlock()
	before, ok := h.seen[host.Bot]
	if ok && before.uid == host.UID && before.pod == host.PodUID && before.container == host.Container {
		return before
	}
	next := sighting{uid: host.UID, pod: host.PodUID, container: host.Container, at: now, first: !ok}
	h.seen[host.Bot] = next
	return next
}

func (h *hosted) take(c caller, report hosting.Report, at time.Time) {
	next := heldReport{uid: c.declared.UID, pod: c.instance.pod, container: c.instance.container, report: report, at: at}
	h.mu.Lock()
	before, ok := h.latest[c.bot]
	h.latest[c.bot] = next
	h.mu.Unlock()
	if before.at = at; ok && before == next {
		return
	}
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

// of is the latest report of the process host runs now, and false where that one sent none.
func (h *hosted) of(host Host) (heldReport, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	held, ok := h.latest[host.Bot]
	return held, ok && held.uid == host.UID && held.pod == host.PodUID && held.container == host.Container
}

// keep drops the reports and the sightings of the Bots of namespace that are not in hosts.
func (h *hosted) keep(namespace string, hosts map[Bot]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for bot := range h.latest {
		if bot.Namespace == namespace && !hosts[bot] {
			delete(h.latest, bot)
		}
	}
	for bot := range h.seen {
		if bot.Namespace == namespace && !hosts[bot] {
			delete(h.seen, bot)
		}
	}
}

// judge is what the place says of host's availability at now (REP-3), and false where it says what it
// said before.
func (h *hosted) judge(host Host, now time.Time) (*Available, bool) {
	place := func(reason, message string) (*Available, bool) {
		return &Available{Reason: reason, Message: message, Generation: host.Generation}, true
	}
	seen := h.see(host, now)
	switch {
	case host.Paused:
		// Whatever runs it still takes no message, and nothing that runs it is no fault (PAUSE-1).
		return place(botv1.ReasonPaused, "Someone stopped the bot. Once it is started again, it takes the messages that wait for it.")
	case !host.Exists && host.Held == botv1.ReasonPaused:
		return place(reasonStarting, "The bot starts again.")
	case !host.Exists && host.Held == "":
		// Nothing has run it yet, or what ran it never reported.
		return nil, false
	case !host.Exists:
		return place(reasonStopped, "Nothing runs the bot.")
	case !host.Reports:
		// A process of an earlier release says nothing, and its silence says nothing of it (HOST-2).
		return nil, true
	case host.Container == "" && host.Ended != Ended{}:
		return place(host.Ended.Reason, host.Ended.Message)
	case host.Container == "":
		return place(reasonStarting, "The bot's process is starting.")
	}
	const silent = "The bot's process has not reported for over a minute."
	held, reported := h.of(host)
	switch {
	case reported && now.Sub(held.at) > hosting.ReportStale:
		return place(reasonUnresponsive, silent)
	case reported:
		return availableOf(held.report, host.Generation), true
	case now.Sub(seen.at) > reportGrace:
		return place(reasonUnresponsive, silent)
	case seen.first && host.Held != "":
		// The process may have reported to the connector before this one: what that one wrote stands
		// until the process has had the time to report again.
		return nil, false
	default:
		return place(reasonStarting, "The bot's process has not reported yet.")
	}
}

// availableOf is report as the condition, of the generation it names, which is at most the Bot's own.
func availableOf(report hosting.Report, generation int64) *Available {
	want := &Available{Reason: report.Reason, Message: report.Message, Generation: min(report.ObservedGeneration, generation)}
	if want.Reason == reasonQueued && want.Message == "" {
		want.Message = "The cluster has no room for the bot's workspace yet."
	}
	return want
}

// judgeHosts judges every served Bot's availability as reports change and every AvailabilityEvery, until
// ctx ends.
func (s *service) judgeHosts(ctx context.Context) {
	tick := time.NewTicker(s.cfg.AvailabilityEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.hosted.changed:
		}
		bounded(s.cfg.AvailabilityEvery, s.syncAvailability)(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(judgeApart, s.cfg.AvailabilityEvery)):
		}
	}
}

// syncAvailability writes the Available condition of each Bot of the served namespaces. What cannot be
// read or written is left for the next pass.
func (s *service) syncAvailability(ctx context.Context) {
	for _, namespace := range s.cfg.Namespaces {
		log := s.cfg.Log.With("namespace", namespace)
		served, err := s.cfg.Bots.Served(ctx, namespace)
		if err != nil {
			log.Warn("the availability pass cannot read a namespace's claim", "error", err)
			continue
		}
		if !served {
			continue
		}
		hosts, err := s.cfg.Hosts.Hosts(ctx, namespace)
		if err != nil {
			log.Warn("the availability pass cannot read a namespace's Bots", "error", err)
			continue
		}
		there := make(map[Bot]bool, len(hosts))
		for _, host := range hosts {
			there[host.Bot] = true
			want, says := s.hosted.judge(host, s.cfg.Now())
			if !says || (want == nil && host.Held == "") {
				continue
			}
			if err := s.cfg.Hosts.WriteAvailable(ctx, host.Bot, host.UID, want); err != nil {
				log.Warn("a Bot's availability is not written", "bot", host.Bot.Name, "error", err)
			}
		}
		s.hosted.keep(namespace, there)
		s.haltPaused(ctx, namespace, hosts)
	}
}

// True is whether the reason is the one of a bot that can take a message.
func (a Available) True() bool { return a.Reason == botv1.ReasonAvailable }
