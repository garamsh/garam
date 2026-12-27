package hostworkspace

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
)

// What the kernel adds to a process's chance to be ended for memory, above
// the daemon, the app and the person's programs (garam ADR-0469 decision
// 15). A command's is the wrapper's own to set.
const (
	conversationScore = 300
	browserScore      = 700
)

const scoreFile = "/proc/self/oom_score_adj"

// scoring is held while this process has another score than its own, which
// is every thread's.
var scoring sync.Mutex

// withScore calls start with this process's score at score or higher, so
// that what it starts has it from its first moment, and then gives the
// process its own again. A score that cannot be set starts all the same.
func withScore(score int, log *slog.Logger, start func() error) error {
	scoring.Lock()
	defer scoring.Unlock()
	raw, err := os.ReadFile(scoreFile)
	if err != nil {
		log.Warn("what starts is not ranked for a shortage of memory", "error", err)
		return start()
	}
	own, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || own >= score {
		return start()
	}
	if err := os.WriteFile(scoreFile, []byte(strconv.Itoa(score)), 0); err != nil {
		log.Warn("what starts is not ranked for a shortage of memory", "error", err)
		return start()
	}
	// Down again to what it was, which the system allows a process that
	// raised itself.
	defer func() {
		if err := os.WriteFile(scoreFile, []byte(strconv.Itoa(own)), 0); err != nil {
			log.Warn("the runner keeps the score it started the sandbox with", "error", err)
		}
	}()

	return start()
}
