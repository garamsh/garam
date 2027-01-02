package worker

// perPlace is the memory of the limit of all bots that one place stands
// for (ADR-0505 decision 10).
const perPlace = 2 << 30

// places is how many turns a PC has room for, where memory is the limit
// of all bots.
func places(memory uint64) int { return max(2, int(memory/perPlace)) }

// room says whether one more worker's turn may begin, where others are
// the turns in hand that are no worker's and workers those that are.
// A chat's turn never waits, so one place stays free for it, but one
// worker is always at work.
func room(memory uint64, others, workers int) bool {
	return workers == 0 || places(memory)-others-workers >= 2
}

// queued is a turn that waits, with the bot that leads its worker.
type queued struct {
	turn   Turn
	worker Worker
}

// next answers which of the waiting, the first queued first, begins: the
// oldest of the lead served longest ago. served counts each lead's
// turns begun, by the order of them.
func next(waiting []queued, served map[string]int) int {
	best := 0
	for i, q := range waiting {
		if served[q.worker.Bot] < served[waiting[best].worker.Bot] {
			best = i
		}
	}
	return best
}
