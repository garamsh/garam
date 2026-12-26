package launch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (l *Launcher) partDir(part Part) string { return filepath.Join(l.places.State, string(part)) }

// mark reads one mark that a run left.
func (r *Run) mark(name string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(r.Marks, name)) //nolint:gosec // the launcher's own folder
	return strings.TrimSpace(string(raw)), err == nil
}

// notePassed ends the trial of a version that says it ran its time.
func (p *PartState) notePassed() {
	if p.Trial == nil || p.Run == nil || p.Run.Version != p.Trial.Version {
		return
	}
	if _, passed := p.Run.mark(markPassed); passed {
		p.pass(p.Trial.Version)
	}
}

// pass has version be the one that last passed.
func (p *PartState) pass(version string) {
	if p.Passed != version {
		p.Before = p.Passed
	}
	p.Passed, p.Trial = version, nil
}

// endRun reads the marks of a run that is over, and adds it to the
// trial of its version. A version fails that ends before it was ready,
// or that ends by itself after it. What ends with the PC or the sign-in
// is no failure of one that was ready once.
func (l *Launcher) endRun(part Part, p *PartState) {
	p.notePassed()
	run := p.Run
	p.Run = nil
	if run == nil || p.Trial == nil || p.Trial.Version != run.Version {
		return
	}
	t := p.Trial
	_, ready := run.mark(markReady)
	t.Ready = t.Ready || ready
	said, ended := run.mark(markEnded)
	seconds, _ := strconv.Atoi(said)
	switch {
	case ended && ready:
		t.BadEnds = 0
		if t.Seconds += seconds; t.ran() >= trialTime {
			p.pass(t.Version)
		}
	case ended && seconds < int(slowStart.Seconds()):
		// Closed before it could tell: it says nothing of the version.
	case t.Ready && l.cutOff(part, run):
	default:
		t.BadEnds++
		t.Seconds = 0
	}
}

// cutOff says whether what a run was in ended since it began: the PC's
// start, and for the app the person's sign-in, with which a desktop
// takes the screen from an app before it could tell that it ends. A
// sign-in that is not known may have ended.
func (l *Launcher) cutOff(part Part, run *Run) bool {
	if run.Boot != l.system.Boot() {
		return true
	}
	if part != App {
		return false
	}
	now := l.system.Session()
	return run.Session == "" || run.Session != now
}

// judge undoes the version on trial at its second bad end, or at the
// first after a press, and answers what it undid. Where the press never
// came as far as a trial, as with a launcher that ended while it copied
// the data, nothing is known of the version: this start passes it over.
func (l *Launcher) judge(part Part, p *PartState) *Refusal {
	if part == App {
		p.over = l.follows.undoes
	}
	if p.Trial == nil || p.Trial.BadEnds < badEnds && (part != App || p.Trial.Version != l.follows.undoes) {
		return nil
	}
	undone := Refusal{Version: p.Trial.Version, At: l.now(), Ready: p.Trial.Ready}
	p.Refused = append(p.Refused, undone)
	p.Trial = p.Trial.Over
	return &undone
}
