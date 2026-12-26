package install

import (
	"strings"

	"github.com/garamsh/garam/lib/versions"
)

// manager is one package manager. Each list is a program and its
// arguments, and the package's path follows reads and installs.
type manager struct {
	format string
	// asks answers says where the manager installed garam.
	asks []string
	says string
	// reads prints a package's name and architecture, with then after the
	// path. arch is this machine's as the manager writes it.
	reads, then []string
	arch        string
	installs    []string
}

// They install as a person who types the command does, and ask nothing:
// a file an administrator changed is kept, and apt waits for another
// that is at work, as dnf does by itself.
var managers = []manager{
	{
		format: versions.Deb, arch: "amd64",
		asks: []string{"dpkg-query", "--show", "--showformat=${db:Status-Status}", name}, says: "installed",
		reads: []string{"dpkg-deb", "--show", "--showformat=name = ${Package}\narch = ${Architecture}\n"},
		installs: []string{
			"apt-get", "--yes", "--option=DPkg::Lock::Timeout=120",
			"--option=Dpkg::Options::=--force-confdef", "--option=Dpkg::Options::=--force-confold", "install",
		},
	},
	{
		format: versions.RPM, arch: "x86_64",
		asks: []string{"rpm", "--query", "--queryformat=%{NAME}", name}, says: name,
		reads:    []string{"rpm", "--query", "--queryformat=name = %{NAME}\narch = %{ARCH}\n", "--package"},
		installs: []string{"dnf", "--assumeyes", "install"},
	},
	{
		format: versions.Arch, arch: "x86_64",
		asks: []string{"pacman", "--query", "--quiet", name}, says: name,
		reads: []string{"bsdtar", "-xOf"}, then: []string{".PKGINFO"},
		installs: []string{"pacman", "--upgrade", "--noconfirm"},
	},
}

func managerOf(format string) manager {
	for _, m := range managers {
		if m.format == format {
			return m
		}
	}
	return manager{}
}

// nameAndArch reads the two from lines of `key = value`, which .PKGINFO
// is of. A key given twice is no package's.
func (m manager) nameAndArch(said string) [2]string {
	var got [2]string
	for line := range strings.Lines(said) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " = ")
		at := 0
		switch key {
		case "name", "pkgname":
		case "arch":
			at = 1
		default:
			continue
		}
		if got[at] != "" {
			return [2]string{}
		}
		got[at] = value
	}
	return got
}
