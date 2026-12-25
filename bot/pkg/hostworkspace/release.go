package hostworkspace

import (
	"path/filepath"
	"slices"
)

// release is the version of the program a run is of. Its files are those of the program at the paths the
// place names, those of the folder own in dir instead.
type release struct {
	version, own, dir string
}

// release is what a run made now is of (Config.Before).
func (p *Provider) release() release {
	if p.cfg.Before != nil && p.cfg.StartRunner != nil {
		if version, dir := p.cfg.Before(); version != "" {
			return release{version: version, own: filepath.Dir(p.bubblewrap.helper), dir: dir}
		}
	}

	return release{version: p.cfg.RunnerVersion}
}

func (r release) file(path string) string {
	if r.dir == "" || filepath.Dir(path) != r.own {
		return path
	}

	return filepath.Join(r.dir, filepath.Base(path))
}

func (r release) command(argv []string) []string {
	argv = slices.Clone(argv)
	argv[0] = r.file(argv[0])

	return argv
}

// of is b with the guest helper of the release.
func (b bubblewrap) of(r release) bubblewrap {
	b.helper = r.file(b.helper)

	return b
}
