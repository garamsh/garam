package launch

import (
	"fmt"
	"iter"
	"os"
	"slices"

	"github.com/garamsh/garam/lib/versions"
)

// notePackage writes down the package's version. One that went down is
// an administrator's choice: it runs though it was undone before, the
// person's above it is turned off, and none above it is gone back to
// (reaches).
func (p *PartState) notePackage(version string) {
	if p.Package != "" && versions.Compare(version, p.Package) < 0 {
		if p.On != "" && versions.Compare(p.On, version) > 0 {
			p.On = ""
		}
		p.Highest = version
		p.Refused = slices.DeleteFunc(p.Refused, func(r Refusal) bool { return r.Version == version })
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
// none. In the place of one turned on that cannot run is the one that
// last passed.
func (p *PartState) choose(d *disk) (chosen installed, back *installed) {
	chosen, picked := d.pkg, !p.refused(d.pkg.Version)
	skipped := false // the one turned on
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
			skipped = true
			fmt.Fprintf(os.Stderr, "garam-launch: %s is passed over: %s\n", p.On, why)
		}
	}
	if !picked || skipped {
		// One that was turned on and is passed over leaves what ran before
		// it, which may be newer than the package's too.
		if to := p.goBack(d, ""); to != nil && (!picked || versions.Compare(to.Version, chosen.Version) > 0) {
			chosen = *to
		}
	}
	return chosen, p.goBack(d, chosen.Version)
}

// goBack answers the version to go back to from except: the one that
// ran until now, on its trial or past it.
func (p *PartState) goBack(d *disk, except string) *installed {
	for v := range p.known(d, p.onTrial()...) {
		if v.Version != except {
			return &v
		}
	}
	return nil
}

// known are the versions on disk that this part can go back to: those
// of first, the one that last passed, the one that passed before it,
// and then the newest that ran or may run. One that was undone is none
// of them.
func (p *PartState) known(d *disk, first ...string) iter.Seq[installed] {
	all := append(slices.Clone(p.EverOn), d.pkg.Version)
	for _, one := range d.previous {
		all = append(all, one.Version)
	}
	slices.SortFunc(all, func(a, b string) int { return versions.Compare(b, a) })
	all = slices.Concat(first, []string{p.Passed, p.Before}, all)
	return func(yield func(installed) bool) {
		seen := map[string]bool{"": true}
		for _, v := range all {
			if seen[v] || p.refused(v) || !p.reaches(v) {
				continue
			}
			seen[v] = true
			if found, err := d.find(v, p.EverOn); err == nil && !yield(found) {
				return
			}
		}
	}
}

// reaches says whether version is no higher than what ran or is
// installed since the package last went down.
func (p *PartState) reaches(version string) bool {
	return versions.Compare(version, p.Package) <= 0 || p.Highest != "" && versions.Compare(version, p.Highest) <= 0
}
