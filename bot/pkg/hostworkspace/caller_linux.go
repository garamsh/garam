package hostworkspace

import (
	"net"
	"os"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// maxAncestors bounds the walk up from a caller to its runner.
const maxAncestors = 64

// CallerBot is the identity of the Bot whose run with no sandbox the process at the other end of conn is
// part of: one in the control group of that run's runner, where the runner has one of its own, or one the
// runner descends to. It answers false where it cannot tell, which includes a process that left both and a
// kernel that gives no descriptor of the peer itself, as before 6.5.
func (p *Provider) CallerBot(conn net.Conn) (string, bool) {
	caller, err := peerOf(conn)
	if err != nil {
		return "", false
	}
	defer func() { _ = unix.Close(caller.pidfd) }()

	return p.botOf(caller)
}

// botOf is CallerBot of the process caller holds.
func (p *Provider) botOf(caller peer) (string, bool) {
	// A number read when the connection was made names whatever process has it now.
	if caller.byNumber {
		return "", false
	}
	runners := p.openRunners()
	if len(runners) == 0 {
		return "", false
	}
	found := callersBot(caller.pid, runners, groupOf)
	// What was read of the number is the caller's only where it has not ended since.
	if ended(caller.pidfd) {
		return "", false
	}

	return found, found != ""
}

// openRunners is the Bot of each runner of a run with no sandbox, by the runner's process number.
func (p *Provider) openRunners() map[int]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	runners := map[int]string{}
	for _, run := range p.live {
		if run.made.Unsandboxed && run.alive() && run.bot != "" && run.runner != nil && run.runner.process.pid != 0 {
			runners[run.runner.process.pid] = run.bot
		}
	}

	return runners
}

// callersBot is the one Bot of runners whose run pid is part of, empty for none or for more than one.
func callersBot(pid int, runners map[int]string, groupOf func(int) (string, error)) string {
	found := map[string]bool{}
	if group, err := groupOf(pid); err == nil {
		own, _ := groupOf(os.Getpid())
		for runner, bot := range runners {
			if unit, ok := runnerUnit(runner, own, groupOf); ok && strings.HasPrefix(group+"/", unit+"/") {
				found[bot] = true
			}
		}
	}
	for at, steps := pid, 0; at > 1 && steps < maxAncestors; at, steps = parentOf(at), steps+1 {
		if bot, ok := runners[at]; ok {
			found[bot] = true
		}
	}
	if len(found) != 1 {
		return ""
	}
	for bot := range found {
		return bot
	}

	return ""
}

// runnerUnit is the control group that holds the runner and what it starts alone, which one that shares
// this process's group, own, does not have.
func runnerUnit(runner int, own string, groupOf func(int) (string, error)) (string, bool) {
	group, err := groupOf(runner)
	if err != nil {
		return "", false
	}
	if path.Base(group) == sandboxGroup {
		group = path.Dir(group)
	}
	if group == "/" || own == "" || strings.HasPrefix(own+"/", group+"/") {
		return "", false
	}

	return group, true
}

// parentOf is the number of the process that pid is a child of, zero where it cannot be read.
func parentOf(pid int) int {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	// The name before the last ")" may hold anything, spaces and parentheses among it.
	stat := string(raw)
	end := strings.LastIndex(stat, ")")
	if end < 0 {
		return 0
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 2 {
		return 0
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}

	return parent
}
