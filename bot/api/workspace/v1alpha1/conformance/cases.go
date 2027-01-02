package conformance

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// file is a path under the data volume the cases write.
const file = v1alpha1.DataPath + "/conformance.txt"

// Cases returns every case of the suite.
func Cases() []Case {
	return []Case{
		{Requirement: "NAME-1", Name: "a name that is not a DNS label is refused", run: nameRefused},
		{Requirement: "SPEC-1", Name: "a spec that breaks a rule is refused", run: specRefused},
		{Requirement: "HOST-1", Name: "a spec with no image is refused where an image runs", run: imageRequired},
		{Requirement: "HOST-1", Name: "a spec naming an image is refused where the host's tools run", run: imageRefused},
		{Requirement: "LIFE-1", Name: "create is idempotent by name and refuses another data volume", run: createIdempotent},
		{Requirement: "LIFE-2", Name: "a created workspace runs, is listed, and is read without its env values", run: createdRuns},
		{Requirement: "LIFE-3", Name: "stop and start are idempotent and reach their phase", run: stopStart},
		{Requirement: "LIFE-4", Name: "delete is idempotent and the name is freed", run: deleteFrees},
		{Requirement: "LIFE-5", Name: "a name the caller does not have is not found", run: unknownName},
		{Requirement: "RUN-1", Name: "guest calls to a stopped workspace are refused", run: notRunning},
		{Requirement: "DATA-1", Name: "the data volume survives a stop and a start", run: dataSurvives},
		{Requirement: "LIFE-7", Name: "create replaces the workload and keeps the data volume", run: workloadReplaced},
		{Requirement: "LIFE-8", Name: "a larger disk grows the data volume in place and keeps its data", run: diskGrown},
		{Requirement: "LIFE-8", Name: "a larger disk is refused without the grow-disk capability", run: diskGrowthRefused},
		{Requirement: "LIFE-8", Name: "a smaller disk is refused and the data kept", run: diskShrinkRefused},
		{Requirement: "EXEC-1", Name: "exec returns the exit code and the output whole", run: execResult},
		{Requirement: "EXEC-2", Name: "stdin reaches the command with the stdin capability", run: stdinTaken},
		{Requirement: "EXEC-2", Name: "stdin is refused without the stdin capability", run: stdinRefused},
		{Requirement: "FILE-1", Name: "a written file reads back whole", run: fileRoundTrip},
		{Requirement: "FILE-1", Name: "a path that is not absolute and clean, or is a system directory, is refused", run: fileRefused},
		{Requirement: "FILE-2", Name: "a read of a missing file is file not found", run: fileMissing},
		{Requirement: "READ-1", Name: "a bounded read returns a file within its bound and refuses a longer one", run: readBounded},
		{Requirement: "READ-1", Name: "a bounded read refuses a bound of zero, a path CheckPath refuses and a missing file", run: readBoundedRefused},
		{Requirement: "FILE-4", Name: "a write creates the missing directories of its path", run: fileParents},
		{Requirement: "ISO-1", Name: "one workspace does not see another's files", run: isolated},
		{Requirement: "DIAL-1", Name: "dial reaches a spec port and refuses another", run: dial},
		{Requirement: "LABEL-1", Name: "labels are answered by every read as written", run: labelsKept},
		{Requirement: "LABEL-1", Name: "labels are refused without the labels capability", run: labelsRefused},
		{Requirement: "SOCK-1", Name: "a socket the caller listens on in a socket directory is reached, made again or not", run: socketReached},
		{Requirement: "SOCK-1", Name: "socket directories are refused without the sockets capability", run: socketsRefused},
		{Requirement: "GATE-1", Name: "gateway hosts are refused without the capability", run: gatewayRefused},
		{Requirement: "GATE-1", Name: "gateway hosts are kept and answered by reads", run: gatewayKept},
		{Requirement: "GATE-2", Name: "secret bindings are refused without the capability", run: bindingsRefused},
		{Requirement: "GATE-2", Name: "secret bindings are kept and answered by reads", run: bindingsKept},
		{Requirement: "GATE-2", Name: "a placeholder other than the gateway's own is refused", run: foreignPlaceholderRefused},
		{Requirement: "SHARE-1", Name: "a shared data volume is refused without the capability", run: sharingRefused},
		{Requirement: "SHARE-1", Name: "a workspace shares another's data volume, live, and removes nothing of it", run: sharedData},
		{Requirement: "SHARE-1", Name: "a shared data volume is another's own, is kept, and holds its workspace while one that shares it runs", run: sharingRules},
		{Requirement: "NET-1", Name: "egress rules are refused without the egress capability", run: egressRefused},
		{Requirement: "NET-1", Name: "egress rules are taken with the egress capability", run: egressTaken},
		{Requirement: "NET-1", Name: "a rule-less workspace on the public network reaches no private, link-local or host address", run: publicNetworkKeepsPrivate},
		{
			Requirement: "NET-1", Name: "a workspace sends nothing its egress rules do not allow",
			Pending: "needs a conformance image that reports what it can reach; the reference implementation sends nothing",
		},
		{Requirement: "SNAP-1", Name: "snapshot is idempotent by name and refuses another workspace's", run: snapshotIdempotent},
		{Requirement: "SNAP-2", Name: "a restore holds the snapshot's data and outlives its source", run: restore},
		{Requirement: "SNAP-2", Name: "a restore of another disk size is refused", run: restoreMismatch},
		{Requirement: "SNAP-3", Name: "snapshot is refused without the snapshot capability", run: snapshotRefused},
	}
}

func nameRefused(t *testing.T, e *env) {
	_, _, err := e.Provider.Create(t.Context(), "Not_A_Label", e.spec())
	wantErr(t, "Create(Not_A_Label)", err, v1alpha1.ErrInvalid)
	e.running(t, e.spec()) // control: the same spec under a valid name is taken
}

func specRefused(t *testing.T, e *env) {
	for name, change := range map[string]func(*v1alpha1.Spec){
		"no cpu":                func(s *v1alpha1.Spec) { s.Resources.CPU = 0 },
		"no memory":             func(s *v1alpha1.Spec) { s.Resources.MemoryBytes = 0 },
		"no disk":               func(s *v1alpha1.Spec) { s.Resources.DiskBytes = 0 },
		"port 0":                func(s *v1alpha1.Spec) { s.Ports = []uint16{0} },
		"a repeated port":       func(s *v1alpha1.Spec) { s.Ports = []uint16{EchoPort, EchoPort} },
		"an env name holding =": func(s *v1alpha1.Spec) { s.Env = map[string]string{"A=B": "c"} },
		"a prefix not in canonical form": func(s *v1alpha1.Spec) {
			s.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.1/24"), Protocol: v1alpha1.ProtocolTCP}}
		},
		"a socket directory of a relative host path": func(s *v1alpha1.Spec) {
			s.SocketDirs = []v1alpha1.SocketDir{{Host: "sockets", Path: socketPath}}
		},
		"a socket directory in the data volume": func(s *v1alpha1.Spec) {
			s.SocketDirs = []v1alpha1.SocketDir{{Host: "/run/sockets", Path: v1alpha1.DataPath + "/sockets"}}
		},
	} {
		spec := e.spec()
		change(&spec)
		_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
		wantErr(t, "Create with "+name, err, v1alpha1.ErrInvalid)
	}
	if !e.caps.HostTools {
		spec := e.spec()
		spec.Image = "registry.example/conformance:latest"
		_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
		wantErr(t, "Create with an image by tag", err, v1alpha1.ErrInvalid)
	}
	e.running(t, e.spec()) // control: the spec as given is taken
}

// anImage is an image by digest, for the cases that name one where none runs.
const anImage = "registry.example/conformance@sha256:0000000000000000000000000000000000000000000000000000000000000000"

func imageRequired(t *testing.T, e *env) {
	if e.caps.HostTools {
		t.Skip("the implementation runs the host's own tools")
	}
	spec := e.spec()
	spec.Image = ""
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with no image", err, v1alpha1.ErrInvalid)
}

func imageRefused(t *testing.T, e *env) {
	if !e.caps.HostTools {
		t.Skip("the implementation runs an image")
	}
	spec := e.spec()
	spec.Image = anImage
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with an image", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec with no image is taken
}

func createIdempotent(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	_, created, err := e.Provider.Create(t.Context(), name, e.spec())
	wantNoErr(t, "Create again", err)
	if created {
		t.Fatalf("Create again with the same spec reported created")
	}
	larger := e.spec()
	larger.Resources.DiskBytes *= 2
	bigger := e.running(t, larger)
	_, _, err = e.Provider.Create(t.Context(), bigger, e.spec())
	wantErr(t, "Create with a smaller disk", err, v1alpha1.ErrConflict)
}

func workloadReplaced(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	want := []byte("kept across a replaced workload\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	other := e.spec()
	other.Env = map[string]string{"CONFORMANCE": "other"}
	ws, created, err := e.Provider.Create(t.Context(), name, other)
	if !wantReplaced(t, e, "Create with other env", err) {
		return
	}
	if created {
		t.Fatalf("Create with other env reported created")
	}
	if ws.Spec.Env["CONFORMANCE"] != v1alpha1.Redacted {
		t.Fatalf("Create with other env answered env %v, want the new spec's", ws.Spec.Env)
	}
	e.waitPhase(t, name, v1alpha1.PhaseRunning)
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile after the workload was replaced: %q, want %q", got, want)
	}
	again, created, err := e.Provider.Create(t.Context(), name, other)
	wantNoErr(t, "Create again with the new spec", err)
	if created || again.Spec.Env["CONFORMANCE"] != v1alpha1.Redacted {
		t.Fatalf("Create again with the new spec: created %v, env %v", created, again.Spec.Env)
	}
}

// diskGrown checks that a Create under a larger disk, and other env with it, grows the data volume in
// place where the implementation reports GrowDisk: it keeps what the volume holds, answers created
// false and the new spec, runs again, and a Create of the same spec again is idempotent (LIFE-8).
func diskGrown(t *testing.T, e *env) {
	if !e.caps.GrowDisk {
		t.Skip("the implementation does not grow a data volume in place (Capabilities.GrowDisk is false)")
	}
	name := e.running(t, e.spec())
	want := []byte("kept across a grown data volume\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	larger := e.spec()
	larger.Resources.DiskBytes *= 2
	larger.Env = map[string]string{"CONFORMANCE": "grown"}
	ws, created, err := e.Provider.Create(t.Context(), name, larger)
	wantNoErr(t, "Create with a larger disk", err)
	if created || ws.Spec.Resources.DiskBytes != larger.Resources.DiskBytes {
		t.Fatalf("Create with a larger disk: created %v, disk %d, want false and %d", created, ws.Spec.Resources.DiskBytes, larger.Resources.DiskBytes)
	}
	e.waitPhase(t, name, v1alpha1.PhaseRunning)
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile after the data volume grew: %q, want %q", got, want)
	}
	again, created, err := e.Provider.Create(t.Context(), name, larger)
	wantNoErr(t, "Create again with the larger disk", err)
	if created || again.Spec.Resources.DiskBytes != larger.Resources.DiskBytes {
		t.Fatalf("Create again with the larger disk: created %v, disk %d", created, again.Spec.Resources.DiskBytes)
	}
}

// diskGrowthRefused checks that an implementation without GrowDisk refuses a larger disk with
// ErrConflict, as any other data difference, and keeps the data (LIFE-8).
func diskGrowthRefused(t *testing.T, e *env) {
	if e.caps.GrowDisk {
		t.Skip("the implementation grows a data volume in place")
	}
	name := e.running(t, e.spec())
	want := []byte("kept across a refused growth\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	larger := e.spec()
	larger.Resources.DiskBytes *= 2
	_, _, err := e.Provider.Create(t.Context(), name, larger)
	wantErr(t, "Create with a larger disk", err, v1alpha1.ErrConflict)
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile after a refused growth: %q, want %q", got, want)
	}
}

// diskShrinkRefused checks that every implementation refuses a smaller disk with ErrConflict and keeps
// the data volume and what it holds (LIFE-8).
func diskShrinkRefused(t *testing.T, e *env) {
	larger := e.spec()
	larger.Resources.DiskBytes *= 2
	name := e.running(t, larger)
	want := []byte("kept across a refused shrink\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	_, _, err := e.Provider.Create(t.Context(), name, e.spec())
	wantErr(t, "Create with a smaller disk", err, v1alpha1.ErrConflict)
	ws, err := e.Provider.Get(t.Context(), name)
	wantNoErr(t, "Get", err)
	if ws.Spec.Resources.DiskBytes != larger.Resources.DiskBytes {
		t.Fatalf("Get after a refused shrink answered disk %d, want %d", ws.Spec.Resources.DiskBytes, larger.Resources.DiskBytes)
	}
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile after a refused shrink: %q, want %q", got, want)
	}
}

func createdRuns(t *testing.T, e *env) {
	spec := e.spec()
	spec.Env = map[string]string{"CONFORMANCE": "value"}
	name := e.running(t, spec)
	got, err := e.Provider.Get(t.Context(), name)
	wantNoErr(t, "Get", err)
	if v := got.Spec.Env["CONFORMANCE"]; v != v1alpha1.Redacted {
		t.Fatalf("Get answered the env value %q, want %q", v, v1alpha1.Redacted)
	}
	list, err := e.Provider.List(t.Context())
	wantNoErr(t, "List", err)
	if !slices.ContainsFunc(list, func(w v1alpha1.Workspace) bool { return w.Name == name }) {
		t.Fatalf("List does not name %s", name)
	}
	if !slices.IsSortedFunc(list, func(a, b v1alpha1.Workspace) int { return cmp.Compare(a.Name, b.Name) }) {
		t.Fatalf("List is not ordered by name")
	}
}

func stopStart(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	for range 2 {
		_, err := e.Provider.Stop(t.Context(), name, 10*time.Second)
		wantNoErr(t, "Stop", err)
	}
	e.waitPhase(t, name, v1alpha1.PhaseStopped)
	for range 2 {
		_, err := e.Provider.Start(t.Context(), name)
		wantNoErr(t, "Start", err)
	}
	e.waitPhase(t, name, v1alpha1.PhaseRunning)
}

func deleteFrees(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	wantNoErr(t, "Delete", e.Provider.Delete(t.Context(), name))
	wantNoErr(t, "Delete again", e.Provider.Delete(t.Context(), name))
	var err error
	gone := e.poll(t, func() bool {
		_, err = e.Provider.Get(t.Context(), name)
		return err != nil
	})
	if !gone {
		t.Fatalf("Get still answers %s after Delete", name)
	}
	wantErr(t, "Get after Delete", err, v1alpha1.ErrNotFound)
	recreated := e.poll(t, func() bool {
		_, _, err = e.Provider.Create(t.Context(), name, e.spec())
		return err == nil
	})
	if !recreated {
		t.Fatalf("the name %s is not freed after Delete: %v", name, err)
	}
}

func unknownName(t *testing.T, e *env) {
	name := e.name(t)
	_, err := e.Provider.Get(t.Context(), name)
	wantErr(t, "Get", err, v1alpha1.ErrNotFound)
	_, err = e.Provider.Start(t.Context(), name)
	wantErr(t, "Start", err, v1alpha1.ErrNotFound)
	_, err = e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"true"}})
	wantErr(t, "Exec", err, v1alpha1.ErrNotFound)
	_, err = e.Provider.GetSnapshot(t.Context(), name)
	wantErr(t, "GetSnapshot", err, v1alpha1.ErrNotFound)
}

func notRunning(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	_, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"true"}})
	wantNoErr(t, "Exec while running", err) // control
	_, err = e.Provider.Stop(t.Context(), name, 10*time.Second)
	wantNoErr(t, "Stop", err)
	e.waitPhase(t, name, v1alpha1.PhaseStopped)
	_, err = e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"true"}})
	wantErr(t, "Exec", err, v1alpha1.ErrNotRunning)
	_, err = e.Provider.ReadFile(t.Context(), name, file)
	wantErr(t, "ReadFile", err, v1alpha1.ErrNotRunning)
	err = e.Provider.WriteFile(t.Context(), name, file, []byte("x"))
	wantErr(t, "WriteFile", err, v1alpha1.ErrNotRunning)
	_, err = e.Provider.Dial(t.Context(), name, EchoPort)
	wantErr(t, "Dial", err, v1alpha1.ErrNotRunning)
}

func dataSurvives(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	want := []byte("kept across a stop\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	_, err := e.Provider.Stop(t.Context(), name, 10*time.Second)
	wantNoErr(t, "Stop", err)
	e.waitPhase(t, name, v1alpha1.PhaseStopped)
	_, err = e.Provider.Start(t.Context(), name)
	wantNoErr(t, "Start", err)
	e.waitPhase(t, name, v1alpha1.PhaseRunning)
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile after a stop and a start: %q, want %q", got, want)
	}
}

func execResult(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	in := []byte("line one\nline two\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, in))
	r, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"cat", file}})
	wantNoErr(t, "Exec cat", err)
	if r.ExitCode != 0 || !bytes.Equal(r.Stdout, in) {
		t.Fatalf("Exec cat %s: exit %d, stdout %q, want 0 and %q", file, r.ExitCode, r.Stdout, in)
	}
	r, err = e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"false"}})
	wantNoErr(t, "Exec false", err)
	if r.ExitCode != 1 {
		t.Fatalf("Exec false: exit %d, want 1", r.ExitCode)
	}
}

func stdinTaken(t *testing.T, e *env) {
	if !e.caps.Stdin {
		t.Skip("the implementation offers no stdin")
	}
	name := e.running(t, e.spec())
	in := []byte("line one\nline two\n")
	r, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"cat"}, Stdin: in})
	wantNoErr(t, "Exec cat", err)
	if r.ExitCode != 0 || !bytes.Equal(r.Stdout, in) {
		t.Fatalf("Exec cat: exit %d, stdout %q, want 0 and %q", r.ExitCode, r.Stdout, in)
	}
}

func stdinRefused(t *testing.T, e *env) {
	if e.caps.Stdin {
		t.Skip("the implementation offers stdin")
	}
	name := e.running(t, e.spec())
	_, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"cat"}, Stdin: []byte("input\n")})
	wantErr(t, "Exec with stdin", err, v1alpha1.ErrUnsupported)
	// control: the same exec without stdin is taken
	_, err = e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"true"}})
	wantNoErr(t, "Exec without stdin", err)
}

func fileRoundTrip(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, []byte("a longer first content\n")))
	want := []byte("second\n")
	wantNoErr(t, "WriteFile again", e.Provider.WriteFile(t.Context(), name, file, want))
	got, err := e.Provider.ReadFile(t.Context(), name, file)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile: %q, want the whole second write %q", got, want)
	}
}

func fileRefused(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	for _, p := range []string{"workspace/relative.txt", v1alpha1.DataPath + "/../etc/x", "/", "/proc/self/environ", "/sys/x", "/dev/x"} {
		wantErr(t, "WriteFile("+p+")", e.Provider.WriteFile(t.Context(), name, p, []byte("x")), v1alpha1.ErrInvalid)
		_, err := e.Provider.ReadFile(t.Context(), name, p)
		wantErr(t, "ReadFile("+p+")", err, v1alpha1.ErrInvalid)
	}
	wantNoErr(t, "WriteFile under the data volume", e.Provider.WriteFile(t.Context(), name, file, []byte("x"))) // control
}

func fileParents(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	deep := v1alpha1.DataPath + "/parents/one/two/deep.txt"
	want := []byte("under directories no one made\n")
	wantNoErr(t, "WriteFile under missing directories", e.Provider.WriteFile(t.Context(), name, deep, want))
	got, err := e.Provider.ReadFile(t.Context(), name, deep)
	wantNoErr(t, "ReadFile", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile: %q, want %q", got, want)
	}
	// The directories now exist, so a second file beside the first needs none made.
	beside := v1alpha1.DataPath + "/parents/one/two/beside.txt"
	wantNoErr(t, "WriteFile beside it", e.Provider.WriteFile(t.Context(), name, beside, want))
	got, err = e.Provider.ReadFile(t.Context(), name, beside)
	wantNoErr(t, "ReadFile beside", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile beside: %q, want %q", got, want)
	}
}

// bounded is the provider's BoundedReader, or skips the case where it reports no BoundedRead.
func bounded(t *testing.T, e *env) v1alpha1.BoundedReader {
	t.Helper()
	if !e.caps.BoundedRead {
		t.Skip("the implementation offers no bounded read")
	}
	r, ok := e.Provider.(v1alpha1.BoundedReader)
	if !ok {
		t.Fatal("the implementation reports BoundedRead and is no BoundedReader")
	}

	return r
}

func readBounded(t *testing.T, e *env) {
	r := bounded(t, e)
	name := e.running(t, e.spec())
	want := []byte("ten bytes!")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, want))
	got, err := r.ReadFileBounded(t.Context(), name, file, int64(len(want)))
	wantNoErr(t, "ReadFileBounded at the file's length", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFileBounded: %q, want %q", got, want)
	}
	got, err = r.ReadFileBounded(t.Context(), name, file, 1<<20)
	wantNoErr(t, "ReadFileBounded well within its bound", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFileBounded: %q, want %q", got, want)
	}
	got, err = r.ReadFileBounded(t.Context(), name, file, int64(len(want))-1)
	wantErr(t, "ReadFileBounded one byte short", err, v1alpha1.ErrFileTooLarge)
	if len(got) != 0 {
		t.Fatalf("ReadFileBounded past its bound returned %d bytes, want none", len(got))
	}
}

func readBoundedRefused(t *testing.T, e *env) {
	r := bounded(t, e)
	name := e.running(t, e.spec())
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), name, file, []byte("x"))) // control
	for _, limit := range []int64{0, -1} {
		_, err := r.ReadFileBounded(t.Context(), name, file, limit)
		wantErr(t, fmt.Sprintf("ReadFileBounded(limit %d)", limit), err, v1alpha1.ErrInvalid)
	}
	for _, p := range []string{"workspace/relative.txt", v1alpha1.DataPath + "/../etc/x", "/", "/proc/self/environ"} {
		_, err := r.ReadFileBounded(t.Context(), name, p, 10)
		wantErr(t, "ReadFileBounded("+p+")", err, v1alpha1.ErrInvalid)
	}
	_, err := r.ReadFileBounded(t.Context(), name, v1alpha1.DataPath+"/absent.txt", 10)
	wantErr(t, "ReadFileBounded of a missing file", err, v1alpha1.ErrFileNotFound)
}

func fileMissing(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	_, err := e.Provider.ReadFile(t.Context(), name, v1alpha1.DataPath+"/absent.txt")
	wantErr(t, "ReadFile of a missing file", err, v1alpha1.ErrFileNotFound)
}

func isolated(t *testing.T, e *env) {
	a, b := e.running(t, e.spec()), e.running(t, e.spec())
	wantNoErr(t, "WriteFile in a", e.Provider.WriteFile(t.Context(), a, file, []byte("a's\n")))
	_, err := e.Provider.ReadFile(t.Context(), a, file)
	wantNoErr(t, "ReadFile in a", err) // control
	_, err = e.Provider.ReadFile(t.Context(), b, file)
	wantErr(t, "ReadFile in b", err, v1alpha1.ErrFileNotFound)
}

func dial(t *testing.T, e *env) {
	name := e.running(t, e.spec())
	// A workspace can be running before its entrypoint listens, so this dial alone is made again.
	var conn net.Conn
	var err error
	e.poll(t, func() bool {
		conn, err = e.Provider.Dial(t.Context(), name, EchoPort)
		return err == nil || errors.Is(err, v1alpha1.ErrInvalid)
	})
	wantNoErr(t, "Dial the echo port", err)
	defer conn.Close()
	want := []byte("echo\n")
	_ = conn.SetDeadline(time.Now().Add(e.Timeout))
	go func() { _, _ = conn.Write(want) }()
	got := make([]byte, len(want))
	_, err = io.ReadFull(conn, got)
	wantNoErr(t, "read the echo", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("echo: %q, want %q", got, want)
	}
	_, err = e.Provider.Dial(t.Context(), name, EchoPort+1)
	wantErr(t, "Dial a port not in the spec", err, v1alpha1.ErrInvalid)
}

func labelsKept(t *testing.T, e *env) {
	if !e.caps.Labels {
		t.Skip("the implementation offers no labels")
	}
	spec := e.spec()
	labels := map[string]string{"bot.garam.sh/bot-uid": "6d3c0f1e-1b2a-4c5d-8e9f-0a1b2c3d4e5f", "attachment": "main"}
	spec.Labels = maps.Clone(labels)
	name := e.name(t)
	created, _, err := e.Provider.Create(t.Context(), name, spec)
	wantNoErr(t, "Create", err)
	if !maps.Equal(created.Spec.Labels, labels) {
		t.Fatalf("Create: labels %v, want %v", created.Spec.Labels, labels)
	}
	e.waitPhase(t, name, v1alpha1.PhaseRunning)
	got, err := e.Provider.Get(t.Context(), name)
	wantNoErr(t, "Get", err)
	if !maps.Equal(got.Spec.Labels, labels) {
		t.Fatalf("Get: labels %v, want %v", got.Spec.Labels, labels)
	}
	all, err := e.Provider.List(t.Context())
	wantNoErr(t, "List", err)
	i := slices.IndexFunc(all, func(w v1alpha1.Workspace) bool { return w.Name == name })
	if i < 0 || !maps.Equal(all[i].Spec.Labels, labels) {
		t.Fatalf("List: %s with labels %v absent", name, labels)
	}
	spec.Labels["attachment"] = "other"
	ws, _, err := e.Provider.Create(t.Context(), name, spec)
	if wantReplaced(t, e, "Create again with other labels", err) && !maps.Equal(ws.Spec.Labels, spec.Labels) {
		t.Fatalf("Create again with other labels answered %v, want %v (LIFE-7)", ws.Spec.Labels, spec.Labels)
	}
}

// wantReplaced checks a Create under a spec that differs in its workload alone, and reports whether it
// replaced the workload (LIFE-7): it fails the case where the implementation replaces none and the
// Create was not ErrConflict, or where it does and the Create failed.
func wantReplaced(t *testing.T, e *env, what string, err error) bool {
	t.Helper()
	if e.NoReplace != "" {
		wantErr(t, what, err, v1alpha1.ErrConflict)
		return false
	}
	wantNoErr(t, what, err)
	return true
}

func labelsRefused(t *testing.T, e *env) {
	if e.caps.Labels {
		t.Skip("the implementation offers labels")
	}
	spec := e.spec()
	spec.Labels = map[string]string{"attachment": "main"}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a label", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec without the label is taken
}

// socketPath is where the suite has a workspace see its socket directory.
const socketPath = "/run/conformance-sockets"

// socketDir makes a directory of the caller's host holding a listening Unix socket, both open to
// the workspace's user whoever that is (SOCK-1), and answers the directory, the socket's name in it
// and the listener, closed when the case ends.
func socketDir(t *testing.T) (string, string, net.Listener) {
	t.Helper()
	// Under /tmp, not t.TempDir: the socket's path stays inside a unix socket's 107 bytes however
	// long the run's TMPDIR is.
	dir, err := os.MkdirTemp("/tmp", "sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // SOCK-1: the workspace's user searches it
		t.Fatal(err)
	}
	const name = "conformance.sock"
	listener := listenSocket(t, filepath.Join(dir, name))

	return dir, name, listener
}

// listenSocket listens on a Unix socket at path that every user may connect to, and accepts and
// closes each connection until the case ends.
func listenSocket(t *testing.T, path string) net.Listener {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	if err := os.Chmod(path, 0o666); err != nil { //nolint:gosec // SOCK-1: the workspace's user connects
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	return listener
}

func socketReached(t *testing.T, e *env) {
	if !e.caps.Sockets {
		t.Skip("the implementation offers no socket directories")
	}
	dir, socket, listener := socketDir(t)
	spec := e.spec()
	spec.SocketDirs = []v1alpha1.SocketDir{{Host: dir, Path: socketPath}}
	name := e.running(t, spec)
	got, err := e.Provider.Get(t.Context(), name)
	wantNoErr(t, "Get", err)
	if !slices.Equal(got.Spec.SocketDirs, spec.SocketDirs) {
		t.Fatalf("Get: socket directories %v, want %v", got.Spec.SocketDirs, spec.SocketDirs)
	}
	connect := func(target string) int32 {
		res, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"connect", target}})
		wantNoErr(t, "Exec connect "+target, err)

		return res.ExitCode
	}
	if code := connect(socketPath + "/" + socket); code != 0 {
		t.Fatalf("connect to the socket: exit %d, want 0", code)
	}
	// The caller makes its socket again, as a restart of its own does: the workspace reaches the new one.
	_ = listener.Close()
	_ = os.Remove(filepath.Join(dir, socket))
	if code := connect(socketPath + "/" + socket); code != 1 {
		t.Fatalf("connect to a socket no one listens on: exit %d, want 1", code)
	}
	listenSocket(t, filepath.Join(dir, socket))
	if code := connect(socketPath + "/" + socket); code != 0 {
		t.Fatalf("connect to the socket made again: exit %d, want 0", code)
	}
	spec.SocketDirs[0].Path = socketPath + "-other"
	ws, _, err := e.Provider.Create(t.Context(), name, spec)
	if wantReplaced(t, e, "Create again with another socket directory", err) && !slices.Equal(ws.Spec.SocketDirs, spec.SocketDirs) {
		t.Fatalf("Create again with another socket directory answered %v, want %v (LIFE-7)", ws.Spec.SocketDirs, spec.SocketDirs)
	}
}

func socketsRefused(t *testing.T, e *env) {
	if e.caps.Sockets {
		t.Skip("the implementation offers socket directories")
	}
	spec := e.spec()
	spec.SocketDirs = []v1alpha1.SocketDir{{Host: t.TempDir(), Path: socketPath}}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a socket directory", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec without it is taken
}

func egressRefused(t *testing.T, e *env) {
	if e.caps.Egress {
		t.Skip("the implementation offers egress rules")
	}
	spec := e.spec()
	spec.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolTCP}}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with an egress rule", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec without the rule is taken
}

func egressTaken(t *testing.T, e *env) {
	if !e.caps.Egress {
		t.Skip("the implementation offers no egress rules")
	}
	spec := e.spec()
	spec.Egress = []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolTCP, Ports: []v1alpha1.PortRange{{First: 443, Last: 443}}}}
	e.running(t, spec)
}

// unreachable are addresses no workspace on the public network reaches: one of each private range,
// the cloud metadata address in both families, and a unique local address.
var unreachable = []string{
	"10.255.255.1:80", "172.16.0.1:80", "192.168.255.254:80", "100.64.0.1:80", "169.254.169.254:80",
	"[fd00:ec2::254]:80", "[fc00::1]:80",
}

func publicNetworkKeepsPrivate(t *testing.T, e *env) {
	if !e.caps.PublicNetwork {
		t.Skip("the implementation offers no public network")
	}
	name := e.running(t, e.spec())
	connect := func(address string) int32 {
		res, err := e.Provider.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: []string{"connect", address}})
		wantNoErr(t, "Exec connect "+address, err)

		return res.ExitCode
	}
	// The control: the command opens a connection where one is to be had.
	echo := fmt.Sprintf("127.0.0.1:%d", EchoPort)
	if code := connect(echo); code != 0 {
		t.Fatalf("connect %s: exit %d, want 0", echo, code)
	}
	for _, address := range append(slices.Clone(unreachable), e.Unreachable...) {
		if code := connect(address); code != 1 {
			t.Errorf("connect %s: exit %d, want 1", address, code)
		}
	}
}

func snapshotIdempotent(t *testing.T, e *env) {
	if !e.caps.Snapshot {
		t.Skip("the implementation offers no snapshot")
	}
	a, b := e.running(t, e.spec()), e.running(t, e.spec())
	snap := e.name(t)
	_, created, err := e.Provider.Snapshot(t.Context(), snap, a)
	wantNoErr(t, "Snapshot", err)
	if !created {
		t.Fatalf("the first Snapshot reported not created")
	}
	_, created, err = e.Provider.Snapshot(t.Context(), snap, a)
	wantNoErr(t, "Snapshot again", err)
	if created {
		t.Fatalf("Snapshot again of the same workspace reported created")
	}
	_, _, err = e.Provider.Snapshot(t.Context(), snap, b)
	wantErr(t, "Snapshot of another workspace under the name", err, v1alpha1.ErrConflict)
}

func restore(t *testing.T, e *env) {
	if !e.caps.Snapshot {
		t.Skip("the implementation offers no snapshot")
	}
	source := e.running(t, e.spec())
	want := []byte("restored\n")
	wantNoErr(t, "WriteFile", e.Provider.WriteFile(t.Context(), source, file, want))
	snap := e.name(t)
	_, _, err := e.Provider.Snapshot(t.Context(), snap, source)
	wantNoErr(t, "Snapshot", err)
	ready := e.poll(t, func() bool {
		s, err := e.Provider.GetSnapshot(t.Context(), snap)
		return err == nil && s.Phase == v1alpha1.SnapshotReady
	})
	if !ready {
		t.Fatalf("snapshot %s did not become ready", snap)
	}
	wantNoErr(t, "Delete the source", e.Provider.Delete(t.Context(), source))
	spec := e.spec()
	spec.FromSnapshot = snap
	restored := e.running(t, spec)
	got, err := e.Provider.ReadFile(t.Context(), restored, file)
	wantNoErr(t, "ReadFile in the restore", err)
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadFile in the restore: %q, want %q", got, want)
	}
	spec.FromSnapshot = e.name(t)
	_, _, err = e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create from a missing snapshot", err, v1alpha1.ErrSnapshotNotFound)
}

func restoreMismatch(t *testing.T, e *env) {
	if !e.caps.Snapshot {
		t.Skip("the implementation offers no snapshot")
	}
	source := e.running(t, e.spec())
	snap := e.name(t)
	_, _, err := e.Provider.Snapshot(t.Context(), snap, source)
	wantNoErr(t, "Snapshot", err)
	spec := e.spec()
	spec.FromSnapshot = snap
	spec.Resources.DiskBytes *= 2
	_, _, err = e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create from the snapshot with twice the disk", err, v1alpha1.ErrInvalid)
	spec.Resources.DiskBytes /= 2
	e.running(t, spec) // control: the snapshot's own size is taken
}

func snapshotRefused(t *testing.T, e *env) {
	if e.caps.Snapshot {
		t.Skip("the implementation offers snapshots")
	}
	name := e.running(t, e.spec())
	_, _, err := e.Provider.Snapshot(t.Context(), e.name(t), name)
	wantErr(t, "Snapshot", err, v1alpha1.ErrUnsupported)
}

func gatewayRefused(t *testing.T, e *env) {
	if e.caps.GatewayHosts {
		t.Skip("the implementation offers gateway hosts")
	}
	spec := e.spec()
	spec.GatewayHosts = []string{"api.anthropic.com:443"}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a gateway host", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec without it is taken
}

func gatewayKept(t *testing.T, e *env) {
	if !e.caps.GatewayHosts {
		t.Skip("the implementation offers no gateway hosts")
	}
	spec := e.spec()
	spec.GatewayHosts = []string{"api.anthropic.com:443", "claude.ai:443"}
	got, err := e.Provider.Get(t.Context(), e.running(t, spec))
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !slices.Equal(got.Spec.GatewayHosts, spec.GatewayHosts) {
		t.Fatalf("a read answered gateway hosts %v, want %v", got.Spec.GatewayHosts, spec.GatewayHosts)
	}
}

func bindingsRefused(t *testing.T, e *env) {
	if e.caps.SecretBindings {
		t.Skip("the implementation offers secret bindings")
	}
	spec := e.spec()
	spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: "conformance-stand-in", Secret: "conformance"}}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a secret binding", err, v1alpha1.ErrUnsupported)
	e.running(t, e.spec()) // control: the spec without it is taken
}

func sharingRefused(t *testing.T, e *env) {
	if e.caps.SharedHome {
		t.Skip("the implementation shares data volumes")
	}
	spec := e.spec()
	spec.HomeOf = e.running(t, e.spec())
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a shared data volume", err, v1alpha1.ErrUnsupported)
}

// sharing makes a workspace and one that shares its data volume.
func sharing(t *testing.T, e *env) (home, sharer v1alpha1.Name, spec v1alpha1.Spec) {
	t.Helper()
	if !e.caps.SharedHome {
		t.Skip("the implementation shares no data volume")
	}
	home = e.running(t, e.spec())
	spec = e.spec()
	spec.HomeOf = home

	return home, e.running(t, spec), spec
}

func sharedData(t *testing.T, e *env) {
	home, sharer, _ := sharing(t, e)
	other := v1alpha1.DataPath + "/shared.txt"
	for _, way := range []struct {
		from, to v1alpha1.Name
		path     string
	}{{home, sharer, file}, {sharer, home, other}} {
		if err := e.Provider.WriteFile(t.Context(), way.from, way.path, []byte("shared")); err != nil {
			t.Fatalf("WriteFile(%s): %v", way.from, err)
		}
		if got, err := e.Provider.ReadFile(t.Context(), way.to, way.path); err != nil || string(got) != "shared" {
			t.Fatalf("ReadFile(%s) = %q, %v, want what the other wrote", way.to, got, err)
		}
	}
	if err := e.Provider.Delete(t.Context(), sharer); err != nil {
		t.Fatalf("Delete(the one that shares): %v", err)
	}
	for _, path := range []string{file, other} {
		if got, err := e.Provider.ReadFile(t.Context(), home, path); err != nil || string(got) != "shared" {
			t.Fatalf("ReadFile(%s) after the delete = %q, %v, want it kept", path, got, err)
		}
	}
}

func sharingRules(t *testing.T, e *env) {
	home, sharer, spec := sharing(t, e)

	again := e.spec()
	again.HomeOf = sharer
	_, _, err := e.Provider.Create(t.Context(), e.name(t), again)
	wantErr(t, "Create sharing one that shares", err, v1alpha1.ErrInvalid)
	again.HomeOf = "no-such-workspace"
	_, _, err = e.Provider.Create(t.Context(), e.name(t), again)
	wantErr(t, "Create sharing one that is not there", err, v1alpha1.ErrNotFound)
	_, _, err = e.Provider.Create(t.Context(), sharer, e.spec())
	wantErr(t, "Create of the sharer with a data volume of its own", err, v1alpha1.ErrConflict)
	_, _, err = e.Provider.Create(t.Context(), home, spec)
	wantErr(t, "Create of the shared one as a sharer", err, v1alpha1.ErrConflict)

	err = e.Provider.Delete(t.Context(), home)
	wantErr(t, "Delete while one that shares it runs", err, v1alpha1.ErrConflict)
	if _, err := e.Provider.Stop(t.Context(), sharer, 0); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	e.waitPhase(t, sharer, v1alpha1.PhaseStopped)
	if err := e.Provider.Delete(t.Context(), home); err != nil {
		t.Fatalf("Delete with its sharer stopped: %v", err)
	}
	if !e.poll(t, func() bool { _, err := e.Provider.Get(t.Context(), home); return errors.Is(err, v1alpha1.ErrNotFound) }) {
		t.Fatalf("%s is still there", home)
	}
	_, err = e.Provider.Start(t.Context(), sharer)
	wantErr(t, "Start with the shared one gone", err, v1alpha1.ErrNotFound)
}

func bindingsKept(t *testing.T, e *env) {
	if !e.caps.SecretBindings {
		t.Skip("the implementation offers no secret bindings")
	}
	if e.BoundSecret == "" {
		t.Fatal("the implementation offers secret bindings and the subject names no secret its caller holds")
	}
	spec := e.spec()
	spec.SecretBindings = []v1alpha1.SecretBinding{
		{Placeholder: "conformance-stand-in-a", Secret: e.BoundSecret},
		{Placeholder: "conformance-stand-in-b", Secret: e.BoundSecret},
	}
	if e.Placeholder != nil {
		// The gateway answers the secret at its own placeholder alone, so one binding names it.
		spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: e.Placeholder(e.BoundSecret), Secret: e.BoundSecret}}
	}
	got, err := e.Provider.Get(t.Context(), e.running(t, spec))
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !slices.Equal(got.Spec.SecretBindings, spec.SecretBindings) {
		t.Fatalf("a read answered secret bindings %v, want %v", got.Spec.SecretBindings, spec.SecretBindings)
	}
}

func foreignPlaceholderRefused(t *testing.T, e *env) {
	if !e.caps.SecretBindings || e.Placeholder == nil {
		t.Skip("the implementation serves any placeholder")
	}
	if e.BoundSecret == "" {
		t.Fatal("the implementation offers secret bindings and the subject names no secret its caller holds")
	}
	own := e.Placeholder(e.BoundSecret)
	spec := e.spec()
	spec.SecretBindings = []v1alpha1.SecretBinding{{Placeholder: "conformance-stand-in", Secret: e.BoundSecret}}
	if own == "conformance-stand-in" {
		t.Fatalf("the implementation's own placeholder is the suite's foreign one, %q", own)
	}
	_, _, err := e.Provider.Create(t.Context(), e.name(t), spec)
	wantErr(t, "Create with a placeholder other than the gateway's own", err, v1alpha1.ErrInvalid)
	e.running(t, e.spec()) // control: the spec without it is taken
}
