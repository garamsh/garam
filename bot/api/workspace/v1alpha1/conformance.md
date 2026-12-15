# Workspace provider v1alpha1 conformance

The tests of `README.md`'s requirements: what each one is, and how a new implementation runs them.

## Running the suite

- **The suite** is `conformance/`: every case in `Cases()`, each a subtest named `<requirement>/<case>`. An implementation plugs in as a `conformance.Subject` (its `Provider`, the conformance image as it runs it, none for one that runs the host's own tools, the resources each workspace gets and the timeout of each wait) and runs `conformance.Run(t, subject)`. The suite drives the implementation through `Provider` alone.
- **`TestReference`** runs it against `workspacefake`, twice: offering every capability and offering none, so each case a capability gates runs on one side and skips on the other. `make test` runs it.
- **Over the wire**, `TestConformance` in `workspacewire/` runs the same suite through `workspacewire.Client` against `workspace-provider-reference` (`workspacefake/cmd/`), built and run as a process of its own, offering every capability and offering none. `make test` runs it.
- **A provider at an endpoint**, in any language, runs the same test with `make conformance-workspace ENDPOINT=unix://<path>.sock`. `WORKSPACE_PROVIDER_IMAGE` names the conformance image as that provider runs it, and is required unless the provider reports `Capabilities.HostTools`, when it is unset; `WORKSPACE_PROVIDER_CPU`, `WORKSPACE_PROVIDER_MEMORY_BYTES` and `WORKSPACE_PROVIDER_DISK_BYTES` size each workspace, 1, 256 MiB and 1 GiB where unset.
- **The conformance image** is what a real implementation runs the suite with. It carries `true`, `false`, `cat` and `connect <host:port|/path>`, which exits 0 where a TCP connection, or a connection to the Unix socket at the path, opens and 1 where it does not, on its `PATH`, and its entrypoint echoes every byte it reads on TCP port 7 (`conformance.EchoPort`). `workspacefake` behaves as that image and runs none. An implementation that runs the host's own tools is run with the same commands on the host's `PATH` and the echo as its entrypoint.
- **A case a capability gates** skips when the implementation reports the other side, with that reason.
- **The caller suite** is `CallerCases()` in the same package, run with `conformance.RunCaller(t, caller)`: the case of VER-2, the one requirement that binds the caller. A caller plugs in as a `conformance.Caller` (read a workspace's phase and a snapshot's through a `Provider`), and the suite serves it a provider that answers a phase a later release may add. `TestReferenceCaller` runs it against `conformance.ReferenceCaller`, the smallest caller that keeps VER-2. Interface 3's caller is the connector, which makes the workspace calls for the bot's process (ADR 0043). It is to bind its own code to the same cases, and does not yet.
- **A pending case** is skipped with its reason. It counts as named, not as passing.
- **Every workspace and snapshot a case makes** is deleted when the case ends, by a name no other case uses.

## Requirements and their tests

| Requirement | Tests |
|---|---|
| NAME-1 | `NAME-1/a name that is not a DNS label is refused`. The other-caller half needs two callers of one backend, which the suite does not hold, and is pending with LIFE-5's |
| SPEC-1 | `SPEC-1/a spec that breaks a rule is refused`: a tag (where an image runs), each zero resource, port 0, a repeated port, an env name holding `=`, a prefix not in canonical form. `TestSpecCheck_SPEC1` holds every rule of `Spec.Check` |
| HOST-1 | `HOST-1/a spec with no image is refused where an image runs`, `HOST-1/a spec naming an image is refused where the host's tools run`. `TestSpecCheck_AnImageIsRequiredUnlessTheHostsToolsRun_HOST1` holds `Spec.CheckHost` |
| LIFE-1 | `LIFE-1/create is idempotent by name and refuses another data volume`: a `Create` under the same spec answers `created` false, and one under a smaller disk is refused |
| LIFE-2 | `LIFE-2/a created workspace runs, is listed, and is read without its env values` |
| LIFE-3 | `LIFE-3/stop and start are idempotent and reach their phase` |
| LIFE-4 | `LIFE-4/delete is idempotent and the name is freed` |
| LIFE-5 | `LIFE-5/a name the caller does not have is not found`. The other-caller half needs two callers of one backend, which the suite does not hold |
| DATA-1 | `DATA-1/the data volume survives a stop and a start` |
| LIFE-7 | `LIFE-7/create replaces the workload and keeps the data volume`: a file under `DataPath` reads back after a `Create` under other env, which answers `created` false and the new spec. A `Subject` whose `NoReplace` says why its backend cannot wants `ErrConflict` |
| LIFE-8 | `LIFE-8/a larger disk grows the data volume in place and keeps its data`, run where `Capabilities.GrowDisk` is true: a file under `DataPath` reads back after a `Create` under a doubled disk and other env, which answers `created` false and the larger disk, and the same `Create` again is idempotent. `LIFE-8/a larger disk is refused without the grow-disk capability`, run where it is false: that `Create` is `ErrConflict` and the file reads back. `LIFE-8/a smaller disk is refused and the data kept`, run on every implementation: a `Create` under half the disk is `ErrConflict`, the read answers the larger disk, and the file reads back |
| RUN-1 | `RUN-1/guest calls to a stopped workspace are refused` |
| EXEC-1 | `EXEC-1/exec returns the exit code and the output whole`, its input written as a file |
| EXEC-2 | `EXEC-2/stdin reaches the command with the stdin capability`, `EXEC-2/stdin is refused without the stdin capability` |
| FILE-1 | `FILE-1/a written file reads back whole`, `FILE-1/a path that is not absolute and clean, or is a system directory, is refused`. `TestCheckPath_FILE1` |
| FILE-2 | `FILE-2/a read of a missing file is file not found` |
| FILE-3 | The implementations' own tests: the suite reaches a workspace only through `Provider`, which plants no link. The Pod provider's are `cmd/workspacefile`'s `TestRun_WriteReplacesALinkAtThePathAndLeavesItsTarget` and `TestRun_WriteThroughALinkedDirectoryExitsLink`. The naru Machine provider holds none until naru#455 |
| READ-1 | `READ-1/a bounded read returns a file within its bound and refuses a longer one`, `READ-1/a bounded read refuses a bound of zero, a path CheckPath refuses and a missing file`, both skipped without the bounded-read capability. That no link is followed, that a FIFO or a file that grew past the bound is refused without blocking, is each implementation's own test, as FILE-3's is, since the suite reaches a workspace only through `Provider`, which plants no link and no FIFO and cannot grow a file between a stat and a read; `pkg/guestfile`'s `TestRead_*` hold it for the Pod, container and host providers, which share `guestfile.Read`: the Pod and container providers' are `cmd/workspacefile`'s `TestRun_BoundedReadFollowsNoLinkAtTheFileOrItsDirectory` and `TestRun_BoundedReadPastItsLimitExitsTooLargeAndWritesNothing`, and the host sandbox's is `TestSandbox_BoundedRead`. The mvmd and naru providers run both cases over their fakes with the capability stated, and hold the bound in `TestReadFileBounded_*`; that their backends follow no link waits for garamsh/mvmd#1019 (mvmd) and garamsh/mvmd#1020 (naru's Machine API), and no test of theirs holds it until then |
| FILE-4 | `FILE-4/a write creates the missing directories of its path`. What the case leaves to the implementations' own tests: no link followed to make a directory, a component that is no directory, and mode 0700. The Pod provider's are `cmd/workspacefile`'s `TestRun_WriteCreatesTheMissingDirectoriesOfItsPath`, `TestRun_WriteThroughALinkedMissingDirectoryExitsLink` and `TestRun_WriteBelowAFileExitsFailureAndWritesNothing` |
| ISO-1 | `ISO-1/one workspace does not see another's files` |
| DIAL-1 | `DIAL-1/dial reaches a spec port and refuses another`. That the listener authenticates every connection is interface 2's AUTH-1, tested there |
| LABEL-1 | `LABEL-1/labels are answered by every read as written`, `LABEL-1/labels are refused without the labels capability`. `TestSpecCheck_SPEC1` and `TestSameSpec_LIFE1` hold the form and the comparison |
| SOCK-1 | `SOCK-1/a socket the caller listens on in a socket directory is reached, made again or not`, `SOCK-1/socket directories are refused without the sockets capability`. That the workspace writes nothing in the directory is each implementation's own test, as the conformance image writes no file. `TestSpecCheck_SPEC1` and `TestSameSpec_LIFE1` hold the form and the comparison |
| GATE-1 | `GATE-1/gateway hosts are refused without the capability`, `GATE-1/gateway hosts are kept and answered by reads`. `TestSpecCheck_SPEC1` and `TestSameSpec_LIFE1` hold the form and the comparison |
| GATE-2 | `GATE-2/secret bindings are refused without the capability`, `GATE-2/secret bindings are kept and answered by reads`, the latter naming `Subject.BoundSecret`, a secret the implementation's caller holds. That the gateway puts the value in a request and the workspace never holds it is the implementation's own test, as the conformance image sends no request. `TestSpecCheck_SPEC1`, `TestSpecCheck_TakesAsManyBindingsAsTheBound_GATE2` and `TestSameSpec_LIFE1` hold the form and the comparison |
| NET-1 | `NET-1/egress rules are refused without the egress capability`, `NET-1/egress rules are taken with the egress capability`, `NET-1/a rule-less workspace on the public network reaches no private, link-local or host address`, with `Subject.Unreachable` naming listeners on the provider's host. That it does reach public addresses is each implementation's own test, as the suite assumes no internet. `NET-1/a workspace sends nothing its egress rules do not allow`, pending a conformance image that reports what it can reach |
| SNAP-1 | `SNAP-1/snapshot is idempotent by name and refuses another workspace's` |
| SNAP-2 | `SNAP-2/a restore holds the snapshot's data and outlives its source`, `SNAP-2/a restore of another disk size is refused` |
| SNAP-3 | `SNAP-3/snapshot is refused without the snapshot capability` |
| VER-1 | `SpecRelease` in this package, read by review: the release is a constant, not behaviour |
| VER-2 | `VER-2/a caller reads a phase it does not know as unknown`, `VER-2/a caller reads a snapshot phase it does not know as unknown`, in the caller suite |
| WIRE-1 | `TestListenAndConnect_WIRE1_WIRE2` for the endpoint's form and no TCP; `TestConformance` for the service on a socket. Who starts a provider, and its configured name, are a place's, which takes no endpoint yet |
| WIRE-2 | `TestListenAndConnect_WIRE1_WIRE2`: the socket's mode and its directory, as `workspacewire.Listen` makes them. One caller per endpoint is the operator's arrangement and is not tested |
| WIRE-3 | `TestConformance` reads the reference provider's `Info`. That a caller holds a wrongly named provider unavailable is pending a caller that takes an endpoint |
| WIRE-4 | `TestValues_WIRE4`, which carries a status with a stop's time (LIFE-6, release 0.16.0), `TestValues_WhatTheGoTypeCannotHoldIsInvalid_WIRE4`; names unparsed on the way by NAME-1's case over the wire |
| WIRE-5 | `TestData_PassesWholeBeyondOneMessage_WIRE5`, `TestData_NoMessageCarriesMoreThanAChunk_WIRE5`, `TestWriteFile_AStreamCutBeforeItsEndWritesNothing_WIRE5` |
| WIRE-6 | `TestDial_WIRE6`, `TestDial_TheWorkspaceClosingEndsTheConnection_WIRE6`, `TestDial_ARefusalAndACancelledOpeningReturnNoConnection_WIRE6` |
| WIRE-7 | `TestRefusals_WIRE7`: every reason with its code, both ways. `TestRefusals_AStatusWithNoKnownReasonMatchesNoSentinel_WIRE7` |
| WIRE-8 | The implementations' own tests: the suite cannot restart a provider, and `workspacefake` keeps its state in memory |
