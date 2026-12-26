package app_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/update"
	"github.com/garamsh/garam/lib/versions"
	"github.com/garamsh/garam/lib/versions/versionstest"
)

// launcher answers what a launcher says, and notes what it is told.
type launcher struct {
	report versions.Report
	err    error
	again  []string
	// brought are the versions it was told lie whole.
	brought []string
}

func (l *launcher) State(context.Context) (versions.Report, error) { return l.report, l.err }

func (l *launcher) Brought(_ context.Context, version string) error {
	l.brought = append(l.brought, version)
	return errors.New("the disk is full")
}

func (l *launcher) TryAgain(_ context.Context, version string) error {
	l.again = append(l.again, version)
	return nil
}

// brings answers what bringing each version ends in.
type brings struct {
	ends  map[string]error
	asked []string
	pc    update.PC
	// packages answers what bringing or installing a version's package
	// ends in, and installed are those installed.
	packages  map[string]error
	installed []string
}

func (b *brings) BringPackage(_ context.Context, _ update.PC, version string) error {
	return b.packages[version]
}

func (b *brings) InstallPackage(_ context.Context, _ update.PC, version string) error {
	b.installed = append(b.installed, version)
	return b.packages[version]
}

func (b *brings) Bring(_ context.Context, pc update.PC, version string) (versions.Manifest, error) {
	b.asked, b.pc = append(b.asked, version), pc
	m := versionstest.Manifest(version)
	m.Urgent = "a hole"
	return m, b.ends[version]
}

const releases = `{"releases":[
 {"version":"0.1.2","files":[{"product":"garam"}]},
 {"version":"0.3.0-rc.1","files":[{"product":"garam"}]},
 {"version":"0.1.0","files":[{"product":"garam"}]},
 {"version":"0.2.0","files":[{"product":"garam"}]},
 {"version":"0.1.1","files":[{"product":"garam"}]}
]}`

func service(t *testing.T, l *launcher, b *brings, more ...app.UpdateOption) *app.UpdateService {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(releases)) }))
	t.Cleanup(server.Close)
	dir := t.TempDir()
	versionstest.Write(t, dir, versionstest.Manifest("0.1.0"), "", nil)
	return app.NewUpdateService("0.1.0", app.UpdateSources{Releases: server.URL}, nil, nil, append(more, app.InApp(l, b, dir))...)
}

func allowed(part versions.PartReport) *launcher {
	return &launcher{report: versions.Report{Allowed: true, Folder: "/versions", SystemPart: 3, App: part}}
}

func TestPrepareUpdate_SaysWhatAPressEnds(t *testing.T) {
	for _, cuts := range []bool{true, false} {
		got, err := service(t, allowed(versions.PartReport{}), &brings{}, app.CutsWork(func(context.Context) bool { return cuts })).PrepareUpdate(t.Context())
		require.NoError(t, err)
		assert.Equal(t, cuts, got.CutsWork)
	}
}

func TestPrepareUpdate(t *testing.T) {
	date := versionstest.Manifest("0.1.0").Date
	down := errors.New("down")
	tests := []struct {
		name  string
		part  versions.PartReport
		ends  map[string]error
		pack  error
		want  app.PreparedUpdate
		err   error
		asked []string
	}{
		{name: "the newest", asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Date: date, Urgent: "a hole"}},
		{name: "one that was pressed", part: versions.PartReport{On: "0.2.0"}, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Date: date, Urgent: "a hole", TurnedOn: true}},
		{name: "a release between first", ends: map[string]error{"0.2.0": update.ErrBetween}, asked: []string{"0.2.0", "0.1.2"}, want: app.PreparedUpdate{Version: "0.1.2", Date: date, Urgent: "a hole"}},
		{name: "none that was undone", part: versions.PartReport{Refused: []string{"0.2.0"}}, asked: []string{"0.1.2"}, want: app.PreparedUpdate{Version: "0.1.2", Date: date, Urgent: "a hole"}},
		{name: "none below one that ran", part: versions.PartReport{Highest: "0.2.0", Refused: []string{"0.2.0"}}},
		{name: "a newer system part", ends: map[string]error{"0.2.0": update.ErrSystemPart}, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Date: date, Urgent: "a hole", AsksPassword: true}},
		{name: "a newer system part, whose package is not downloaded", ends: map[string]error{"0.2.0": update.ErrSystemPart}, pack: update.ErrDownload, asked: []string{"0.2.0"}, err: update.ErrDownload},
		{name: "a newer system part, whose release lists no package", ends: map[string]error{"0.2.0": update.ErrSystemPart}, pack: update.ErrNone, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageSystem}},
		{name: "a newer system part on a PC that installs none from the app", ends: map[string]error{"0.2.0": update.ErrSystemPart}, pack: update.ErrSystemPart, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageSystem}},
		{name: "a key that expired", ends: map[string]error{"0.2.0": update.ErrKey}, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageKey}},
		{name: "a home that runs nothing", ends: map[string]error{"0.2.0": update.ErrBarred}, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageRuns}},
		{name: "one that does not start here", ends: map[string]error{"0.2.0": update.ErrRuns}, asked: []string{"0.2.0"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageStart}},
		{name: "releases with nothing for an app", ends: map[string]error{"0.2.0": update.ErrNone, "0.1.2": update.ErrNone, "0.1.1": update.ErrNone}, asked: []string{"0.2.0", "0.1.2", "0.1.1"}, want: app.PreparedUpdate{Version: "0.2.0", Package: app.PackageNone}},
		{name: "a storage that is down", ends: map[string]error{"0.2.0": down}, asked: []string{"0.2.0"}, err: down},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &brings{ends: tt.ends, packages: map[string]error{"0.2.0": tt.pack}}
			l := allowed(tt.part)
			got, err := service(t, l, b).PrepareUpdate(t.Context())
			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.asked, b.asked)
			if got.Version != "" && got.Package == "" && !got.AsksPassword {
				assert.Equal(t, []string{got.Version}, l.brought)
			} else {
				assert.Empty(t, l.brought, "the one before may be all there is")
			}
			if len(b.asked) > 0 {
				assert.Equal(t, "/versions", b.pc.Folder)
				assert.Equal(t, 3, b.pc.SystemPart)
				assert.Equal(t, "0.1.0", b.pc.Running.Version)
			}
		})
	}
}

func TestInstallUpdate(t *testing.T) {
	l, b := allowed(versions.PartReport{}), &brings{packages: map[string]error{"0.2.0": update.ErrPassword}}
	s := service(t, l, b)
	require.ErrorIs(t, s.InstallUpdate(t.Context(), "0.2.0"), update.ErrPassword)
	require.NoError(t, s.InstallUpdate(t.Context(), "0.1.2"))
	// The system's update brought it meanwhile, so nothing is asked.
	l.report.Package = "0.2.0"
	require.NoError(t, s.InstallUpdate(t.Context(), "0.2.0"))
	assert.Equal(t, []string{"0.2.0", "0.1.2"}, b.installed)
	l.report.Allowed = false
	require.Error(t, s.InstallUpdate(t.Context(), "0.3.0"))
	assert.Len(t, b.installed, 2)
}

func TestPrepareUpdate_BringsNothingWhereTheAppMayNot(t *testing.T) {
	for name, l := range map[string]*launcher{
		"no launcher started it":          {err: launched.ErrNoLauncher},
		"the administrator turned it off": {},
	} {
		t.Run(name, func(t *testing.T) {
			b := &brings{}
			s := service(t, l, b)
			got, err := s.PrepareUpdate(t.Context())
			require.NoError(t, err)
			assert.Equal(t, app.PreparedUpdate{}, got)
			assert.Empty(t, b.asked)
			found, err := s.CheckUpdate(t.Context())
			require.NoError(t, err)
			assert.True(t, found.Available)
			assert.False(t, found.InApp)
			assert.Equal(t, l.err == nil, found.Managed)
			assert.False(t, found.ViaSystem, "this PC may have no repository to take it from")
		})
	}
}

func TestCheckUpdate_SaysThatTheAppBringsIt(t *testing.T) {
	found, err := service(t, allowed(versions.PartReport{}), &brings{}).CheckUpdate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, app.Update{Current: "0.1.0", Latest: "0.2.0", Available: true, InApp: true, CurrentDate: versionstest.Manifest("0.1.0").Date}, found)
}

func TestPrepareUpdate_BringsNoVersionThatThePackageBrought(t *testing.T) {
	for _, installed := range []string{"0.1.2", "0.2.0"} {
		l, b := allowed(versions.PartReport{}), &brings{}
		l.report.Package = installed
		got, err := service(t, l, b).PrepareUpdate(t.Context())
		require.NoError(t, err)
		if installed == "0.2.0" {
			assert.Empty(t, b.asked)
			assert.Equal(t, app.PreparedUpdate{Version: "0.2.0", TurnedOn: true}, got)
		} else {
			assert.Equal(t, []string{"0.2.0"}, b.asked, "a newer one is brought")
			assert.Equal(t, "0.2.0", got.Version)
		}
	}
	// One that did not start here is not what the next start runs.
	l, b := allowed(versions.PartReport{Highest: "0.2.0", Refused: []string{"0.2.0"}}), &brings{}
	l.report.Package = "0.2.0"
	got, err := service(t, l, b).PrepareUpdate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, app.PreparedUpdate{}, got)
}

func TestPrepareUpdate_GoesByTheVersionThatRuns(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(releases)) }))
	t.Cleanup(server.Close)
	start := func(dir string, b *brings) *app.UpdateService {
		return app.NewUpdateService("0.1.0", app.UpdateSources{Releases: server.URL}, nil, nil, app.InApp(allowed(versions.PartReport{}), b, dir))
	}
	dir := t.TempDir()
	versionstest.Write(t, dir, versionstest.Manifest("0.1.0"), "", nil)
	b := &brings{}
	s := start(dir, b)
	require.NoError(t, os.RemoveAll(dir))
	versionstest.Write(t, dir, versionstest.Manifest("0.1.1"), "", nil)
	_, err := s.PrepareUpdate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "0.1.0", b.pc.Running.Version, "the package was upgraded while the app runs")

	// One whose folder was replaced before it was read.
	b = &brings{}
	_, err = start(dir, b).PrepareUpdate(t.Context())
	require.Error(t, err)
	assert.Empty(t, b.asked)
}

func TestWentBackFrom(t *testing.T) {
	l := allowed(versions.PartReport{Undone: "0.2.0"})
	// Also where the administrator turned updates in the app off: the
	// package's version is on trial as well.
	l.report.Allowed = false
	s := service(t, l, &brings{})
	from, err := s.WentBackFrom(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "0.2.0", from)
	require.NoError(t, s.TryAgain(t.Context(), from))
	assert.Equal(t, []string{"0.2.0"}, l.again)

	from, err = service(t, &launcher{err: launched.ErrNoLauncher}, &brings{}).WentBackFrom(t.Context())
	require.NoError(t, err)
	assert.Empty(t, from)
}
