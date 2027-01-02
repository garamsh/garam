package hostworkspace

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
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

// aFetchingPlaceOfCodex is a place that fetched Codex, and the files it did: each in a folder of its own.
func aFetchingPlaceOfCodex(t *testing.T) (Config, map[string]string, string) {
	t.Helper()
	files := map[string]string{
		"codex":                fetchedProgram(t, "codex", "codex"),
		"codex-code-mode-host": fetchedProgram(t, "codex-code-mode-host", "host"),
		"codex-acp":            fetchedProgram(t, "codex-acp.mjs", "script"),
	}
	node := fetchedProgram(t, "node", "node")
	cfg := aFetchingPlace(t, nil)
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint}}
	cfg.Fetched = fetchedFrom(files, map[string]string{"codex-acp": node})

	return cfg, files, node
}

var aCodex = v1alpha1.Spec{Resources: resources, Labels: map[string]string{HarnessLabel: "codex"}}

// TestFetched_AScriptAndWhatRunsItAreOnNoPath holds that Codex's workspace names to its adapter the
// fetched Codex, the script that speaks for it and what runs the script, that the last two are on no
// PATH of the workspace's, that the program Codex runs tools in is beside it, and that the workspace
// writes none of the four, with Landlock and without.
func TestFetched_AScriptAndWhatRunsItAreOnNoPath(t *testing.T) {
	requireSandbox(t)
	cfg, files, node := aFetchingPlaceOfCodex(t)
	for _, noLandlock := range []bool{false, true} {
		p := newTestProvider(t, cfg)
		p.noLandlock = noLandlock
		running(t, p, "w", aCodex)

		code, out := run(t, p, "w", "sh", "-c", `"$`+engineprograms.CodexVariable+`"; "$`+engineprograms.CodexACPRunnerVariable+`"; `+
			`"$`+engineprograms.CodexACPScriptVariable+`"; command -v codex; "$(dirname "$(command -v codex)")/codex-code-mode-host"; `+
			`command -v codex-acp codex-acp.mjs; case "$PATH" in *.scripts*) echo on the PATH;; esac`)
		assert.Zero(t, code, out)
		assert.Equal(t, "codex\nnode\nscript\n"+enginesPath+"/codex\nhost\n", out)
		for _, file := range []string{
			`"$` + engineprograms.CodexVariable + `"`, enginesPath + "/codex-code-mode-host",
			`"$` + engineprograms.CodexACPRunnerVariable + `"`, `"$` + engineprograms.CodexACPScriptVariable + `"`,
		} {
			for _, write := range []string{"echo x > " + file, "rm -f " + file} {
				code, out := run(t, p, "w", "sh", "-c", write)
				assert.NotZero(t, code, "%s: %s", write, out)
			}
		}
		for _, file := range []string{files["codex"], files["codex-code-mode-host"], files["codex-acp"], node} {
			content, err := os.ReadFile(file) //nolint:gosec // the test's own file
			require.NoError(t, err)
			assert.Contains(t, string(content), "#!/bin/sh\necho ")
		}
	}
}

// TestFetched_CodexDoesNotStartWithoutTheProgramItRunsToolsIn holds that a workspace of Codex is not
// made where one of its files is missing.
func TestFetched_CodexDoesNotStartWithoutTheProgramItRunsToolsIn(t *testing.T) {
	requireSandbox(t)
	cfg, files, _ := aFetchingPlaceOfCodex(t)
	delete(files, "codex-code-mode-host")
	p := newTestProvider(t, cfg)

	_, _, err := p.Create(t.Context(), "w", aCodex)
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Delete(t.Context(), "w") })

	waitPhase(t, p, "w", v1alpha1.PhaseFailed)
}

// TestFetched_TellsEveryFileACodexWasGiven holds that no file of Codex's engine that a run was given is
// left out of those in use.
func TestFetched_TellsEveryFileACodexWasGiven(t *testing.T) {
	requireSandbox(t)
	cfg, files, _ := aFetchingPlaceOfCodex(t)
	p := newTestProvider(t, cfg)
	running(t, p, "w", aCodex)

	given, told := p.ProgramsInUse()
	assert.True(t, told)
	assert.ElementsMatch(t, slices.Collect(maps.Values(files)), given)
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

// TestFetched_GivesNoOpencodeOfThePersons holds that the opencode in the person's home, which a workspace
// is given where the system holds none (bot ADR 0157), is not one a place that fetches engines gives.
func TestFetched_GivesNoOpencodeOfThePersons(t *testing.T) {
	p, _, own := anOpencodePlace(t)
	fetched := fetchedProgram(t, "opencode", "fetched")
	p.cfg.Fetched = func(string) (string, string) { return fetched, "" }

	sb := p.sandbox("w", opencodeSpec, p.layout("w", false), p.release())

	require.NoError(t, sb.err)
	assert.Subset(t, sb.binds, []string{"--ro-bind", fetched, "/.garam/engines/opencode"})
	assert.NotContains(t, sb.binds, own)
}

// TestFetched_TellsWhatItsRunsWereGiven holds that the place says which fetched files its runs that go
// on were given, and none once they ended.
func TestFetched_TellsWhatItsRunsWereGiven(t *testing.T) {
	requireSandbox(t)
	files := map[string]string{"claude": fetchedProgram(t, "claude", "fetched")}
	p := newTestProvider(t, aFetchingPlace(t, files))
	assert.True(t, p.FetchesEngines())
	used := func() []string {
		given, told := p.ProgramsInUse()
		assert.True(t, told)
		return given
	}
	assert.Empty(t, used())

	running(t, p, "w", v1alpha1.Spec{Resources: resources})
	assert.Equal(t, []string{files["claude"]}, used())

	require.NoError(t, p.Delete(t.Context(), "w"))
	assert.Eventually(t, func() bool { return len(used()) == 0 }, 10*time.Second, 10*time.Millisecond)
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
			files := map[string]string{"claude": engine, "codex": engine, "codex-acp": engine, "codex-code-mode-host": engine}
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
