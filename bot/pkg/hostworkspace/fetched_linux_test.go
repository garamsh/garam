package hostworkspace

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// fetchedProgram is a program file of its own folder that says says.
func fetchedProgram(t *testing.T, name, says string) string {
	t.Helper()
	file := filepath.Join(shortDir(t), name)
	require.NoError(t, os.WriteFile(file, []byte("#!/bin/sh\necho "+says+"\n"), 0o700)) //nolint:gosec // the test runs it

	return file
}

// fetchedFrom answers the programs of files, each run with its file of runners.
func fetchedFrom(files, runners map[string]string) func(string) (string, string) {
	return func(program string) (string, string) { return files[program], runners[program] }
}

// aFetchingPlace is a place whose fetched programs are those of files, and whose workspaces' PATH holds
// another claude and opencode, as a system's would.
func aFetchingPlace(t *testing.T, files map[string]string) Config {
	t.Helper()
	cfg := testConfig(t)
	system := filepath.Dir(fetchedProgram(t, "claude", "the system's"))
	require.NoError(t, os.WriteFile(filepath.Join(system, "opencode"), []byte("#!/bin/sh\necho the system's\n"), 0o700)) //nolint:gosec // the test runs it
	cfg.ReadOnly = append(cfg.ReadOnly, system)
	cfg.Env = maps.Clone(cfg.Env)
	cfg.Env["PATH"] = system + ":" + cfg.Env["PATH"]
	cfg.Fetched = fetchedFrom(files, nil)

	return cfg
}

// TestFetched_AWorkspaceRunsTheFetchedProgramAndCannotChangeIt holds that a workspace of a place that
// fetches engines runs the fetched file though its PATH holds another, that no other file of the folder
// it is in is there, and that it writes neither the file nor its folder, with Landlock and without.
func TestFetched_AWorkspaceRunsTheFetchedProgramAndCannotChangeIt(t *testing.T) {
	requireSandbox(t)
	file := fetchedProgram(t, "claude", "fetched")
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(file), "beside"), nil, 0o600))
	for _, noLandlock := range []bool{false, true} {
		p := newTestProvider(t, aFetchingPlace(t, map[string]string{"claude": file}))
		p.noLandlock = noLandlock
		running(t, p, "w", v1alpha1.Spec{})

		code, out := run(t, p, "w", "sh", "-c", `claude; "$`+claudeCommandVariable+`"; command -v claude`)
		assert.Zero(t, code, out)
		assert.Equal(t, "fetched\nfetched\n"+enginesPath+"/claude\n", out)
		code, out = run(t, p, "w", "sh", "-c", "test ! -e "+file+" && test ! -e "+filepath.Dir(file)+"/beside && ls "+enginesPath)
		assert.Zero(t, code, out)
		assert.Equal(t, "claude\n", out)
		for _, write := range []string{"echo x > " + enginesPath + "/claude", "rm " + enginesPath + "/claude", "mv /tmp " + enginesPath + "/claude"} {
			code, out := run(t, p, "w", "sh", "-c", write)
			assert.NotZero(t, code, "%s: %s", write, out)
		}
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, "#!/bin/sh\necho fetched\n", string(content))
	}
}

// TestFetched_AScriptAndWhatRunsItAreOnNoPath holds that Codex's workspace names to its adapter the
// fetched Codex, the script that speaks for it and what runs the script, and that the last two are on no
// PATH of the workspace's.
func TestFetched_AScriptAndWhatRunsItAreOnNoPath(t *testing.T) {
	requireSandbox(t)
	codex, script := fetchedProgram(t, "codex", "codex"), fetchedProgram(t, "codex-acp.mjs", "script")
	node := fetchedProgram(t, "node", "node")
	cfg := aFetchingPlace(t, nil)
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint}}
	cfg.Fetched = fetchedFrom(map[string]string{"codex": codex, "codex-acp": script}, map[string]string{"codex-acp": node})
	p := newTestProvider(t, cfg)
	running(t, p, "w", v1alpha1.Spec{Labels: map[string]string{HarnessLabel: "codex"}})

	code, out := run(t, p, "w", "sh", "-c", `"$`+engineprograms.CodexVariable+`"; "$`+engineprograms.CodexACPRunnerVariable+`"; `+
		`"$`+engineprograms.CodexACPScriptVariable+`"; command -v codex; command -v codex-acp codex-acp.mjs; `+
		`case "$PATH" in *.scripts*) echo on the PATH;; esac`)
	assert.Zero(t, code, out)
	assert.Equal(t, "codex\nnode\nscript\n"+enginesPath+"/codex\n", out)
}

func TestFetched_AWorkspaceDoesNotStartWithoutItsEnginesProgram(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, aFetchingPlace(t, nil))

	_, _, err := p.Create(t.Context(), "w", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Delete(t.Context(), "w") })

	waitPhase(t, p, "w", v1alpha1.PhaseFailed)
}

// TestFetched_AProgramFetchedAnewReplacesTheRun holds that a run is outdated once the place has another
// file of its engine, or has none of it any more, and not before.
func TestFetched_AProgramFetchedAnewReplacesTheRun(t *testing.T) {
	requireSandbox(t)
	files := map[string]string{"claude": fetchedProgram(t, "claude", "old")}
	p := newTestProvider(t, aFetchingPlace(t, files))
	running(t, p, "w", v1alpha1.Spec{Resources: resources})
	replaces := func() bool {
		out, err := p.Replaces(t.Context(), "w", v1alpha1.Spec{Resources: resources})
		require.NoError(t, err)

		return out
	}
	assert.False(t, replaces())

	files["claude"] = fetchedProgram(t, "claude", "new")
	assert.True(t, replaces())
	_, _, err := p.Create(t.Context(), "w", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "w", v1alpha1.PhaseRunning)
	assert.False(t, replaces())
	_, out := run(t, p, "w", "claude")
	assert.Equal(t, "new\n", out)

	delete(files, "claude")
	assert.True(t, replaces())
}

func TestFetched_LooksForEnginesNowhereElse(t *testing.T) {
	system := shortDir(t)
	for _, name := range []string{"claude", "opencode"} {
		require.NoError(t, os.WriteFile(filepath.Join(system, name), nil, 0o700)) //nolint:gosec // executable, as an engine is
	}
	files := map[string]string{}
	p := &Provider{commandPath: system, cfg: Config{
		ClaudeCommand: filepath.Join(system, "claude"),
		Fetched:       fetchedFrom(files, nil),
	}}

	assert.Equal(t, []string{"claude"}, p.MissingPrograms(ClaudeHarness))
	assert.Equal(t, []string{"opencode"}, p.MissingPrograms("opencode"))
	assert.Equal(t, []string{"codex", "codex-acp"}, p.MissingPrograms("codex"))
	_, _, err := p.ClaudeProgram()
	require.ErrorIs(t, err, ErrNoProgram)

	files["claude"] = fetchedProgram(t, "claude", "fetched")
	assert.Empty(t, p.MissingPrograms(ClaudeHarness))
	file, _, err := p.ClaudeProgram()
	require.NoError(t, err)
	assert.Equal(t, files["claude"], file)
}

// TestFetched_TellsWhatItsRunsWereGiven holds that the place says which fetched files its runs that go
// on were given, and none once they ended.
func TestFetched_TellsWhatItsRunsWereGiven(t *testing.T) {
	requireSandbox(t)
	files := map[string]string{"claude": fetchedProgram(t, "claude", "fetched")}
	p := newTestProvider(t, aFetchingPlace(t, files))
	assert.True(t, p.FetchesEngines())
	assert.Empty(t, p.ProgramsInUse())

	running(t, p, "w", v1alpha1.Spec{Resources: resources})
	assert.Equal(t, []string{files["claude"]}, p.ProgramsInUse())

	require.NoError(t, p.Delete(t.Context(), "w"))
	assert.Eventually(t, func() bool { return len(p.ProgramsInUse()) == 0 }, 10*time.Second, 10*time.Millisecond)
	assert.False(t, (&Provider{}).FetchesEngines())
}

// TestFetched_ChangesNothingWhereThePlaceFetchesNone holds the settings of a place that fetches nothing
// to what they were, so that no run of one is made again.
func TestFetched_ChangesNothingWhereThePlaceFetchesNone(t *testing.T) {
	before := digest(struct {
		ReadOnly      []string
		Env           map[string]string
		ClaudeCommand string
		PublicNetwork bool
		EgressGateway string
		LoginDir      string
		Logins        string
		Engines       map[string]string
		PersonHome    string
	}{ClaudeCommand: "/c", Engines: map[string]string{}})

	assert.Equal(t, before, Config{ClaudeCommand: "/c"}.settings())
	assert.NotEqual(t, before, Config{ClaudeCommand: "/c", Fetched: fetchedFrom(nil, nil)}.settings())
}

// TestFetched_ASignInRunsTheFetchedProgram holds that what a person does with an account runs the
// fetched program too, and nothing where there is none.
func TestFetched_ASignInRunsTheFetchedProgram(t *testing.T) {
	requireSandbox(t)
	for harness := range loginFiles {
		t.Run(harness, func(t *testing.T) {
			p, _, ran := aPlaceOfAnEngine(t, harness, anOwner(t))
			engine := anEngine(t)
			files := map[string]string{"claude": engine, "codex": engine, "codex-acp": engine}
			p.cfg.Fetched = fetchedFrom(files, nil)

			code, said := ran(p.RunEngine, map[string]string{"EXIT": "7"})
			assert.Equal(t, 7, code)
			assert.Equal(t, "args sign in", said[0])

			clear(files)
			_, err := p.RunEngine(t.Context(), EngineCommand{Harness: harness, Account: DefaultAccount})
			assert.ErrorIs(t, err, ErrNoProgram)
		})
	}
}
