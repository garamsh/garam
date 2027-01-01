package runleft

import (
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"
)

// EndOthers kills every process of the system but its first, this one and those this one descends
// from, and answers an error that names what is left, nil where nothing is. It is for a computer that
// is a bot's alone: on any other it ends what is not the bot's. It needs no entry and no parenthood,
// so a process that left its group and cleared its environment is found too. It gives up as End does.
func EndOthers() error {
	if _, found := readProcesses()[os.Getpid()]; !found {
		return errors.New("the list of processes does not show this one")
	}

	return settle(settleLimit, endOthersOnce)
}

// endOthersOnce is endOnce for every process EndOthers kills.
func endOthersOnce(seen processes) (all processes, left []string, again bool) {
	self := os.Getpid()
	all = readProcesses()
	for pid, p := range all {
		if pid == 1 || all.descends(self, pid) || p.flags&flagKernel != 0 {
			continue
		}
		if p.ended() {
			// One that ended since the reading before may have started another.
			if _, before := seen[pid]; !before {
				again = true
			}
			continue
		}
		again = true
		_ = syscall.Kill(pid, syscall.SIGKILL)
		if len(left) < maxNamed {
			left = append(left, strconv.Itoa(pid)+" "+p.name)
		}
	}

	return all, left, again
}

// settle calls once until two readings in a row say that nothing is left, or limit has passed.
func settle(limit time.Duration, once func(seen processes) (all processes, left []string, again bool)) error {
	var left []string
	seen := processes{}
	quiet := 0
	for deadline := time.Now().Add(limit); quiet < 2 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		all, named, again := once(seen)
		seen, left = all, named
		if again {
			quiet = 0
		} else {
			quiet++
		}
	}

	return leftOf(quiet, left)
}
