package app

import (
	"testing"
	"testing/fstest"
)

func TestFromRepository(t *testing.T) {
	const releases = "https://dl.garam.sh/garam"
	const app = "/usr/bin/garam-desktop"
	apt := "deb [signed-by=/etc/apt/keyrings/garam.asc arch=amd64] " + releases + "/apt stable main\n"
	rpm := "[garam]\nbaseurl=" + releases + "/rpm/x86_64\nenabled=1\n"
	pacman := "[options]\n[garam]\nServer = " + releases + "/arch/$arch\n"
	deb822 := "Types: deb\nURIs: " + releases + "/apt/\nSuites: stable\n"

	for name, tc := range map[string]struct {
		exe   string
		files map[string]string
		want  bool
	}{
		"apt list":              {app, map[string]string{"etc/apt/sources.list.d/garam.list": apt}, true},
		"apt sources.list":      {app, map[string]string{"etc/apt/sources.list": apt}, true},
		"apt deb822":            {app, map[string]string{"etc/apt/sources.list.d/garam.sources": deb822}, true},
		"apt deb822 off":        {app, map[string]string{"etc/apt/sources.list.d/garam.sources": deb822 + "Enabled: no\n"}, false},
		"apt commented out":     {app, map[string]string{"etc/apt/sources.list.d/garam.list": "# " + apt}, false},
		"apt another address":   {app, map[string]string{"etc/apt/sources.list.d/garam.list": "deb https://elsewhere.test/apt stable main\n"}, false},
		"dnf":                   {app, map[string]string{"etc/yum.repos.d/garam.repo": rpm}, true},
		"dnf off":               {app, map[string]string{"etc/yum.repos.d/garam.repo": "[garam]\nbaseurl=" + releases + "/rpm/x86_64\nenabled=0\n"}, false},
		"dnf off after another": {app, map[string]string{"etc/yum.repos.d/garam.repo": "[garam]\nenabled=0\nbaseurl=" + releases + "/rpm/x86_64\n[other]\nenabled=1\n"}, false},
		"pacman":                {app, map[string]string{"etc/pacman.conf": pacman}, true},
		"pacman included": {app, map[string]string{
			"etc/pacman.conf":         "[options]\nInclude = /etc/pacman.d/*.conf\n",
			"etc/pacman.d/garam.conf": pacman,
		}, true},
		"pacman commented out":  {app, map[string]string{"etc/pacman.conf": "#Server = " + releases + "/arch/x86_64\n"}, false},
		"nothing registered":    {app, nil, false},
		"not the package's app": {"/home/a/garam.AppImage", map[string]string{"etc/pacman.conf": pacman}, false},
	} {
		t.Run(name, func(t *testing.T) {
			system := fstest.MapFS{}
			for file, content := range tc.files {
				system[file] = &fstest.MapFile{Data: []byte(content)}
			}
			if got := FromRepository(tc.exe, system, releases+"/")(); got != tc.want {
				t.Errorf("FromRepository() = %v, want %v", got, tc.want)
			}
		})
	}
}
