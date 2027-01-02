package hostworkspace

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/garamsh/garam/bot/api/engineprograms"
)

// enginesPath is where a workspace has the programs of its engine that the place fetched.
const enginesPath = "/.garam/engines"

// fetchedMount gives a workspace of harness the fetched programs of its engine, and no other copy of
// them: each file is bound read-only, alone, in a folder at the head of its PATH, and claude and codex are
// named to their adapters besides. A script is bound beside the file that runs it, in a folder no PATH
// names, and both are named to the adapter alone. A workspace of an engine that has a program not fetched
// does not start, so that one the system holds is never run in its place. It answers the file of each
// program on the PATH, and does nothing where the place fetches none.
func (p *Provider) fetchedMount(s *sandboxSpec, harness string) (map[string]string, error) {
	if p.cfg.Fetched == nil {
		return nil, nil
	}
	within, env := map[string]string{}, map[string]string{}
	bind := func(file, at string) string {
		if s.unsandboxed {
			return file
		}
		s.binds = append(s.binds, "--ro-bind", file, at)
		return at
	}
	programs := engineprograms.Of(harness)
	for _, program := range programs {
		file, runner := p.cfg.Fetched(program)
		if file == "" {
			return nil, fmt.Errorf("%w: %s", ErrNoProgram, program)
		}
		if s.programs == nil {
			s.programs = map[string]string{}
		}
		s.programs[program] = file
		if runner == "" {
			within[program] = bind(file, enginesPath+"/"+program)
			continue
		}
		// Only codex-acp is a script, and its adapter is told where both are.
		folder := enginesPath + "/.scripts/" + program + "/"
		env[engineprograms.CodexACPRunnerVariable] = bind(runner, folder+filepath.Base(runner))
		env[engineprograms.CodexACPScriptVariable] = bind(file, folder+filepath.Base(file))
	}
	// A program another starts by its place is bound there and named to no one.
	for _, program := range engineprograms.Beside(harness) {
		file, _ := p.cfg.Fetched(program)
		if file == "" {
			return nil, fmt.Errorf("%w: %s", ErrNoProgram, program)
		}
		s.programs[program] = file
		bind(file, enginesPath+"/"+program)
	}
	if len(programs) == 0 {
		return nil, nil
	}
	path := s.environment()["PATH"]
	for _, at := range within {
		// One folder for all of them in a sandbox; each program's own where there is none.
		if dir := filepath.Dir(at); !onPath(dir, path) {
			path = dir + string(filepath.ListSeparator) + path
		}
	}
	env["PATH"] = path
	if claude := within["claude"]; claude != "" {
		env[claudeCommandVariable] = claude
	}
	if codex := within["codex"]; codex != "" {
		env[engineprograms.CodexVariable] = codex
	}
	s.env = append(s.env, env)

	return within, nil
}

// FetchesEngines reports whether the place runs the engines it fetched and no other.
func (p *Provider) FetchesEngines() bool { return p.cfg.Fetched != nil }

// ProgramsInUse are the fetched files that the runs that go on were given, and false where a run goes on
// that did not say, as one taken over from another version of garam-bot does not: it may use any of them.
func (p *Provider) ProgramsInUse() ([]string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var files []string
	told := true
	for _, run := range p.live {
		if !run.alive() {
			continue
		}
		told = told && !run.untold
		for _, file := range run.made.Programs {
			files = append(files, file)
		}
	}

	return files, told
}

// onPath reports whether path, a PATH, names dir.
func onPath(dir, path string) bool {
	return slices.Contains(filepath.SplitList(path), dir)
}
