package launch

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/garamsh/garam/lib/versions"
)

// allowed reads the administrator's file. A line `in-app-updates = on`
// or no such line leaves updates in the app on, and any other value, or
// a file that cannot be read, turns them off.
func allowed(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the administrator's file
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	on := true
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		key, value, _ := strings.Cut(lines.Text(), "=")
		if strings.TrimSpace(key) == "in-app-updates" {
			on = strings.TrimSpace(value) == "on"
		}
	}
	return on && lines.Err() == nil
}

// notePackage writes down the package's version. One that went down is
// an administrator's choice, and turns off the person's above it.
func (p *PartState) notePackage(version string) {
	if p.Package != "" && versions.Compare(version, p.Package) < 0 {
		if p.On != "" && versions.Compare(p.On, version) > 0 {
			p.On = ""
		}
		p.Highest = version
	}
	p.Package = version
}

// refuses says why a version of the person's is not to run, and "" where
// it may.
func (p *PartState) refuses(v installed) string {
	switch {
	case p.refused(v.Version):
		return "it was undone"
	case v.Version == p.Passed || v.Version == p.Current:
		return ""
	case p.Highest != "" && versions.Compare(v.Version, p.Highest) < 0:
		return "it is below " + p.Highest + ", which ran"
	case p.Current != "" && versions.Compare(p.Current, v.Follows) < 0:
		return "it follows none below " + v.Follows + ", and " + p.Current + " ran last"
	}
	return ""
}

// choose answers the version to run, the newer of the one turned on and
// the package's, and the one to go back to from it, nil where there is
// none.
func (p *PartState) choose(d *disk) (chosen installed, back *installed) {
	chosen, picked := d.pkg, !p.refused(d.pkg.Version)
	if p.On != "" && (!picked || versions.Compare(p.On, d.pkg.Version) > 0) {
		found, err := d.owned(p.On)
		why := ""
		if err != nil {
			why = err.Error()
		} else {
			why = p.refuses(found)
		}
		if why == "" {
			chosen, picked = found, true
		} else {
			fmt.Fprintf(os.Stderr, "garam-launch: %s is passed over: %s\n", p.On, why)
		}
	}
	if !picked {
		if to := p.goBack(d, ""); to != nil {
			chosen = *to
		}
	}
	return chosen, p.goBack(d, chosen.Version)
}

// goBack answers the version that last passed, or else the newest on
// disk that ran or may run and was not undone, leaving out except.
func (p *PartState) goBack(d *disk, except string) *installed {
	known := slices.Clone(p.EverOn)
	known = append(known, d.pkg.Version)
	if previous, err := ofPackage(d.places.Previous); err == nil {
		known = append(known, previous.Version)
	}
	slices.SortFunc(known, func(a, b string) int { return versions.Compare(b, a) })
	if p.Passed != "" {
		known = slices.Insert(known, 0, p.Passed)
	}
	for _, v := range known {
		if v == except || p.refused(v) {
			continue
		}
		if found, err := d.find(v, p.EverOn); err == nil {
			return &found
		}
	}
	return nil
}
