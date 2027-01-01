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
// them: each file is bound read-only, alone, in a folder at the head of its PATH, and claude is named to
// its adapter besides. A workspace of an engine that has a program not fetched does not start, so that one
// the system holds is never run in its place. It answers the file of each program in the sandbox, and does
// nothing where the place fetches none.
func (p *Provider) fetchedMount(s *sandboxSpec, harness string) (map[string]string, error) {
	if p.cfg.Fetched == nil {
		return nil, nil
	}
	within := map[string]string{}
	for _, program := range engineprograms.Of(harness) {
		file := p.cfg.Fetched(program)
		if file == "" {
			return nil, fmt.Errorf("%w: %s", ErrNoProgram, program)
		}
		if s.programs == nil {
			s.programs = map[string]string{}
		}
		s.programs[program] = file
		at := file
		if !s.unsandboxed {
			at = enginesPath + "/" + program
			s.binds = append(s.binds, "--ro-bind", file, at)
		}
		within[program] = at
	}
	if len(within) == 0 {
		return nil, nil
	}
	env := map[string]string{}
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
	s.env = append(s.env, env)

	return within, nil
}

// FetchesEngines reports whether the place runs the engines it fetched and no other.
func (p *Provider) FetchesEngines() bool { return p.cfg.Fetched != nil }

// ProgramsInUse are the fetched files that the runs that go on were given.
func (p *Provider) ProgramsInUse() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var files []string
	for _, run := range p.live {
		if run.alive() {
			for _, file := range run.made.Programs {
				files = append(files, file)
			}
		}
	}

	return files
}

// onPath reports whether path, a PATH, names dir.
func onPath(dir, path string) bool {
	return slices.Contains(filepath.SplitList(path), dir)
}
