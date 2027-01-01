package enginechange

import (
	"encoding/json"
	"fmt"
	"time"
)

// turnBack is how long after a process's start a run is begun to be one of those that show that no turn of before
// is left: garam hands a turn out again 30 seconds after it did, the oldest first.
const turnBack = time.Minute

// record is what is kept on a bot's workspace of its engine and its runs, so a connector that starts again goes on
// with it.
type record struct {
	// Engine is the engine the bot runs on, as its last process had it, and Process that process.
	Engine  string `json:"engine"`
	Process string `json:"process"`
	// Started is when the process was first seen.
	Started time.Time `json:"started"`
	// Left is how many turns the processes of before may have left, which garam hands out again, and Done how
	// many runs begun turnBack after Started have ended since.
	Left int `json:"left,omitempty"`
	Done int `json:"done,omitempty"`
	// Unused is whether no run has begun since the change to Engine.
	Unused bool `json:"unused,omitempty"`
	// Way is the way in hand, empty between two runs, and Run garam's name of the last run, which stays after
	// its way has ended. Counts is whether that run is one of Done once it has ended.
	Way    string `json:"way,omitempty"`
	Run    string `json:"run,omitempty"`
	Counts bool   `json:"counts,omitempty"`
	// Next is the engine the word is given for. No way opens while it is set.
	Next string `json:"next,omitempty"`
	// Forced is the last generation whose change an administrator had done at once, which serves for no other
	// change, and End how far the end of Engine is for it.
	Forced int64  `json:"forced,omitempty"`
	End    ending `json:"end,omitempty"`
	// Body is whether a body of the bot may be there.
	Body bool `json:"body,omitempty"`
}

// ending is how far the end of an engine is that an administrator had changed at once. No call of its process is
// served while it is set.
type ending string

const (
	// endsNow is from the mark until no Pod of the engine is left, and hasEnded from then until a process on
	// another engine calls.
	endsNow  ending = "now"
	hasEnded ending = "done"
)

// refuses is whether a call of a process on engine is not served, since Engine is ended or has been.
func (r record) refuses(engine string) bool {
	return r.End == endsNow || r.End == hasEnded && engine == r.Engine
}

// parse reads the record raw holds, the zero one where it is empty.
func parse(raw string) (record, error) {
	if raw == "" {
		return record{}, nil
	}
	var held record
	if err := json.Unmarshal([]byte(raw), &held); err != nil {
		return record{}, fmt.Errorf("what is kept of the bot's runs is not read: %w", err)
	}

	return held, nil
}

// calledBy is the record once a process on engine has called at now.
func (r record) calledBy(engine, process string, now time.Time) record {
	switch {
	case r.Engine == "":
		// Nothing is known of before, so a turn and a body may be left.
		return record{Engine: engine, Process: process, Started: now, Left: 1, Body: true}
	case r.Engine == engine && r.Process == process:
		return r
	case r.Engine != engine && r.Next != "":
		// The change is done. No run has begun since the word, which was given once no turn of before was left, or
		// where an administrator gave the last one up.
		return record{
			Engine: engine, Process: process, Started: now, Unused: true, Body: r.Body || engine == Body, Forced: r.Forced,
		}
	}
	r.Engine, r.Process, r.Started = engine, process, now
	r.Body = r.Body || engine == Body
	r.Counts = false
	if r.Next == "" && !r.Unused {
		r.Left++
		r.Done = 0
	}

	return r
}

// holds is whether the run of way is the one in hand, or the last one again under another name of its way. Two runs
// without a name are not one.
func (r record) holds(way, run string) bool {
	return way == r.Way || run != "" && run == r.Run
}

// between is the record once the run before has ended: its process takes another turn only when that run's is
// answered or acknowledged.
func (r record) between() record {
	if r.Way != "" || !r.Counts {
		return r
	}
	r.Counts = false
	if r.Done++; r.Done > r.Left {
		r.Left, r.Done = 0, 0
	}

	return r
}

// settled is whether no turn of before can come again, between two runs.
func (r record) settled() bool {
	return r.Way == "" && (r.Unused || r.Left == 0)
}

// begun is the record once the run has begun at now with way in hand. A run without a name may be the one before,
// come again, and counts for none.
func (r record) begun(way, run string, now time.Time) record {
	r.Way, r.Run, r.Unused = way, run, false
	r.Counts = run != "" && r.Left > 0 && now.Sub(r.Started) >= turnBack

	return r
}
