package launch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (l *Launcher) runDir(part Part) string { return filepath.Join(l.partDir(part), "run") }

func (l *Launcher) partDir(part Part) string { return filepath.Join(l.places.State, string(part)) }

// mark reads one mark of the part's last run.
func (l *Launcher) mark(part Part, name string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(l.runDir(part), name)) //nolint:gosec // the launcher's own folder
	return strings.TrimSpace(string(raw)), err == nil
}

// notePassed ends the trial of a version that says it ran its time.
func (l *Launcher) notePassed(part Part, p *PartState) {
	if p.Trial == nil || p.Run == nil || p.Run.Version != p.Trial.Version {
		return
	}
	if _, passed := l.mark(part, markPassed); passed {
		p.pass()
	}
}

func (p *PartState) pass() { p.Passed, p.Trial = p.Trial.Version, nil }

// endRun reads the marks of a run that is over, and adds it to the
// trial of its version.
func (l *Launcher) endRun(part Part, p *PartState) {
	l.notePassed(part, p)
	run := p.Run
	p.Run = nil
	if run == nil || p.Trial == nil || p.Trial.Version != run.Version {
		return
	}
	t := p.Trial
	_, ready := l.mark(part, markReady)
	t.Ready = t.Ready || ready
	said, ended := l.mark(part, markEnded)
	seconds, _ := strconv.Atoi(said)
	switch {
	case ended && (ready || seconds < int(slowStart.Seconds())):
		if t.Seconds += seconds; t.ran() >= trialTime {
			p.pass()
		}
	case !ended && part == App && l.leftWithSession(run):
	default:
		t.BadEnds++
		t.Seconds = 0
	}
}

// leftWithSession says whether the person signed out since the run
// began and in again without a restart of the PC. The desktop takes the
// screen away from an app before it could tell that it ends.
func (l *Launcher) leftWithSession(run *Run) bool {
	now := l.system.Session()
	return run.Boot == l.system.Boot() && run.Session != "" && now != "" && run.Session != now
}

// judge undoes the version on trial at its second bad end, and answers
// what it undid.
func (p *PartState) judge(now time.Time) *Refusal {
	if p.Trial == nil || p.Trial.BadEnds < badEnds {
		return nil
	}
	undone := Refusal{Version: p.Trial.Version, At: now, Ready: p.Trial.Ready}
	p.Refused = append(p.Refused, undone)
	p.Trial = nil
	return &undone
}
