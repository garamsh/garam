package runleft_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/runleft"
)

// A process holds no environment to read while it is starting another program, and is ended all
// the same.
func TestEnd_EndsAProcessThatIsStartingAProgram(t *testing.T) {
	script := t.TempDir() + "/again"
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexec \"$0\"\n"), 0o700))
	for i := range 40 {
		mark := runleft.Mark()
		cmd := exec.Command(script)
		cmd.Env = []string{mark}
		require.NoError(t, cmd.Start())
		time.Sleep(time.Duration(i%5) * time.Millisecond)

		runleft.End(mark, 0)

		ended := make(chan struct{})
		go func() { _ = cmd.Wait(); close(ended) }()
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
			<-ended
			assert.Fail(t, "a process runs on", "round %d, process %s", i, strconv.Itoa(cmd.Process.Pid))
			return
		}
	}
}

// A process may start another and end after the list was read, so one reading that names none is
// not enough.
func TestEnd_EndsAChildStartedWhileTheListWasRead(t *testing.T) {
	for i := range 40 {
		mark := runleft.Mark()
		left := filepath.Join(t.TempDir(), "left")
		cmd := exec.Command("sh", "-c", `sleep "$1"; sleep 30 >/dev/null 2>&1 & echo $! >"$0"`,
			left, fmt.Sprintf("0.%03d", i*5))
		cmd.Env = []string{mark, "PATH=" + os.Getenv("PATH")}
		require.NoError(t, cmd.Start())

		runleft.End(mark, 0)
		_ = cmd.Wait()

		raw, err := os.ReadFile(left)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			continue
		}
		if !assert.Eventually(t, func() bool { return !runs(pid) }, 2*time.Second, 10*time.Millisecond, "round %d, process %d runs on", i, pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			return
		}
	}
}

// runs is whether pid is a process that has not ended.
func runs(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")

	return err == nil && !strings.HasPrefix(string(stat[bytes.LastIndexByte(stat, ')')+1:]), " Z")
}

// adopterVariable has the test's binary run TestAdopt's part: a program that adopts, as an adapter
// does, since a test's own process starts processes that are no run's.
const adopterVariable = "GARAM_TEST_RUNLEFT_ADOPTER"

// adopterSays is what the adopter prints of its one End.
type adopterSays struct {
	Clean  bool // what End answered
	Bare   bool // a detached process with no environment runs on
	Nested bool // so does what such a process started
	Forged bool // so does one that wrote itself an entry
	Other  bool // a detached process with another run's entry runs on
	Engine bool // the process kept runs on
	Tool   bool // so does what it started
	Zombie bool // an ended child is not waited for
	Sees   bool // End can know what is left, and could not before Adopt
	Opened bool // a child of its user reads its environment, though it reads another child's
}

func TestMain(m *testing.M) {
	if os.Getenv(adopterVariable) == "" {
		os.Exit(m.Run())
	}
	part := adopter
	if os.Getenv(chainVariable) != "" {
		part = chained
	}
	if os.Getenv(earlierVariable) != "" {
		part = twice
	}
	if err := part(os.Getenv(adopterVariable)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// chainVariable has the adopter leave a chain instead. Its value is the pause of a step.
const chainVariable = "GARAM_TEST_RUNLEFT_CHAIN"

// chainSays is what the adopter prints of the chains it left.
type chainSays struct {
	Begun  int // chains that ran when End was called
	Missed int // chains of which a step ran on although End said that none was left
}

// chain is a program that starts a child and ends, again and again, each step in a session of its
// own, and whose last step stays. It locks the file it is named, which each step inherits, so the
// lock is free only once none of them runs.
const chain = `
import fcntl, os, sys, time
held = open(sys.argv[1], "w")
fcntl.flock(held, fcntl.LOCK_EX)
open(sys.argv[1] + ".begun", "w").close()
pause = float(sys.argv[2])
for _ in range(3000):
    if os.fork():
        os._exit(0)
    time.sleep(pause)
time.sleep(60)
`

// earlierVariable has the adopter end a run with no time for it, and then end another run.
const earlierVariable = "GARAM_TEST_RUNLEFT_EARLIER"

// twice leaves a process of a run that has ended and one of a run that goes on, ends a third run and
// says which of the two runs on.
func twice(string) error {
	if err := runleft.Adopt(); err != nil {
		return err
	}
	earlier, going, last := runleft.Mark(), runleft.Mark(), runleft.Mark()
	var pids [2]int
	for i, mark := range []string{earlier, going} {
		cmd := exec.Command("sleep", "60")
		cmd.Env = []string{mark, "PATH=" + os.Getenv("PATH")}
		if err := cmd.Start(); err != nil {
			return err
		}
		pids[i] = cmd.Process.Pid
	}
	defer func() { _ = syscall.Kill(pids[1], syscall.SIGKILL) }()
	_ = runleft.EndWithin(earlier, 0, 0)
	_ = runleft.End(last, 0)

	return json.NewEncoder(os.Stdout).Encode(map[string]bool{"Earlier": runs(pids[0]), "Going": runs(pids[1])})
}

// chained leaves a chain three times, ends each and says of how many a step ran on.
func chained(dir string) error {
	if err := runleft.Adopt(); err != nil {
		return err
	}
	var said chainSays
	for i := range 3 {
		mark, lock := runleft.Mark(), filepath.Join(dir, strconv.Itoa(i))
		cmd := exec.Command("python3", "-c", chain, lock, os.Getenv(chainVariable))
		cmd.Env = []string{mark, "PATH=" + os.Getenv("PATH")}
		if err := cmd.Run(); err != nil {
			return err
		}
		if _, err := os.Stat(lock + ".begun"); err == nil && locked(lock) {
			said.Begun++
		}
		left := runleft.End(mark, 0)
		if left == nil && locked(lock) {
			said.Missed++
		}
		runleft.Reap(0)
	}

	return json.NewEncoder(os.Stdout).Encode(said)
}

// locked is whether a process holds the lock of the file at path.
func locked(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()

	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil
}

// adopter leaves the processes adopterSays names, ends the run and says what is left of them.
func adopter(dir string) error {
	before := runleft.Sees()
	if err := runleft.Adopt(); err != nil {
		return err
	}
	sees := !before && runleft.Sees()
	reads := func(pid int) bool {
		return exec.Command("cat", "/proc/"+strconv.Itoa(pid)+"/environ").Run() == nil
	}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		return err
	}
	opened := reads(os.Getpid()) || !reads(child.Process.Pid)
	_ = child.Process.Kill()
	_ = child.Wait()
	mark, other := runleft.Mark(), runleft.Mark()
	// Each line starts its processes and ends, so that they are detached from what started them.
	lines := map[string]string{
		mark: `env -i setsid sh -c 'sleep 60 & echo $! >nested.part; mv nested.part nested; echo $$ >bare.part; mv bare.part bare; wait' >/dev/null 2>&1 &
GARAM_BOT_RUN=mine setsid sh -c 'echo $$ >forged.part; mv forged.part forged; exec sleep 60' >/dev/null 2>&1 &`,
		other: `setsid sh -c 'echo $$ >other.part; mv other.part other; exec sleep 60' >/dev/null 2>&1 &`,
	}
	for entry, line := range lines {
		cmd := exec.Command("sh", "-c", line)
		cmd.Dir, cmd.Env = dir, []string{entry, "PATH=" + os.Getenv("PATH")}
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	engine := exec.Command("sh", "-c", `sleep 60 & echo $! >tool.part; mv tool.part tool; wait`)
	engine.Dir, engine.Env = dir, []string{mark, "PATH=" + os.Getenv("PATH")}
	if err := engine.Start(); err != nil {
		return err
	}
	pids := map[string]int{"engine": engine.Process.Pid}
	for _, name := range []string{"bare", "nested", "forged", "other", "tool"} {
		for pids[name] == 0 {
			raw, _ := os.ReadFile(filepath.Join(dir, name))
			pids[name], _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			time.Sleep(time.Millisecond)
		}
	}

	clean := runleft.End(mark, engine.Process.Pid) == nil
	runleft.Reap(engine.Process.Pid)

	said := adopterSays{Clean: clean, Bare: runs(pids["bare"]), Nested: runs(pids["nested"]), Forged: runs(pids["forged"]), Other: runs(pids["other"]),
		Engine: runs(pids["engine"]), Tool: runs(pids["tool"]), Sees: sees, Opened: opened}
	_, err := os.Stat("/proc/" + strconv.Itoa(pids["bare"]))
	said.Zombie = err == nil
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}

	return json.NewEncoder(os.Stdout).Encode(said)
}

// A program that adopts finds what cleared its environment or wrote its own entry, and touches neither the engine it keeps
// nor another run's processes.
func TestAdopt_EndsWhatHidesItsEntryAndNothingOfAnotherRun(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), adopterVariable+"="+t.TempDir())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	require.NoError(t, err)

	var said adopterSays
	require.NoError(t, json.Unmarshal(out, &said))

	assert.Equal(t, adopterSays{Clean: true, Other: true, Engine: true, Tool: true, Sees: true}, said)
}

// A process that starts another and ends, again and again, is in no reading while it runs, and what
// it leaves behind is.
func TestEnd_DoesNotMissAChainOfProcessesThatEachStartTheNext(t *testing.T) {
	for _, pause := range []string{"0.00005", "0.0001", "0.0002"} {
		t.Run(pause, func(t *testing.T) {
			cmd := exec.Command(os.Args[0])
			cmd.Env = append(os.Environ(), adopterVariable+"="+t.TempDir(), chainVariable+"="+pause)
			cmd.Stderr = os.Stderr
			out, err := cmd.Output()
			require.NoError(t, err)

			var said chainSays
			require.NoError(t, json.Unmarshal(out, &said))

			require.Positive(t, said.Begun, "no chain ran when it was to be ended")
			assert.Zero(t, said.Missed)
		})
	}
}

// A run whose processes were not all ended in time is one that has ended all the same, so its
// processes are the next end's.
func TestEnd_EndsWhatAnEarlierEndLeft(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), adopterVariable+"="+t.TempDir(), earlierVariable+"=1")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	require.NoError(t, err)

	assert.JSONEq(t, `{"Earlier": false, "Going": true}`, string(out))
}
