package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/launched"
	"github.com/garamsh/garam/garam-desktop/internal/update"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/versions"
)

// Version is the version this build was made as, set at link time by
// the package build (`-X .../internal/app.Version=`). A build without
// one is a development build and asks nobody to update.
var Version = ""

// The environment the check reads, and what it uses where one is unset:
// the release storage's public address, whose index.json lists the
// releases, and the page that offers them with the signing key's
// fingerprint.
const (
	envReleasesURL = "GARAM_RELEASES_URL"
	envDownloadURL = "GARAM_DOWNLOAD_URL"

	DefaultReleasesURL = "https://dl.garam.sh/garam"
	DefaultDownloadURL = "https://garam.sh/download"
)

// UpdateSources are the two addresses a check uses.
type UpdateSources struct {
	// Releases is the storage address whose index.json lists releases.
	Releases string
	// Download is the page that offers them.
	Download string
}

// UpdateSourcesFromEnvironment reads GARAM_RELEASES_URL and
// GARAM_DOWNLOAD_URL, each defaulting where unset. An address that is
// not an http(s) URL is an error rather than a silent fallback.
func UpdateSourcesFromEnvironment(getenv func(string) string) (UpdateSources, error) {
	read := func(name, fallback string) (string, error) {
		raw := getenv(name)
		if raw == "" {
			return fallback, nil
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "", errorx.New(errorx.KindInvalidArgument, name+" is not an http(s) address")
		}
		return strings.TrimRight(raw, "/"), nil
	}
	releases, err := read(envReleasesURL, DefaultReleasesURL)
	if err != nil {
		return UpdateSources{}, err
	}
	download, err := read(envDownloadURL, DefaultDownloadURL)
	if err != nil {
		return UpdateSources{}, err
	}
	return UpdateSources{Releases: releases, Download: download}, nil
}

// maxReleases bounds what the app reads of the list.
const maxReleases = 1 << 20

// Update is what a check found.
type Update struct {
	// Current is this app's version, empty for a development build.
	Current string `json:"current"`
	// CurrentDate is when that release was made, and zero where InApp is
	// false.
	CurrentDate time.Time `json:"currentDate"`
	// Latest is the newest release of the garam package this app may
	// move to; empty when garam.sh lists none.
	Latest string `json:"latest"`
	// Available is true when Latest is newer than Current.
	Available bool `json:"available"`
	// DownloadURL is the page that offers the release and shows the key
	// its packages are checked against.
	DownloadURL string `json:"downloadUrl"`
	// ViaSystem is true when the system update brings the app's: this PC
	// takes them from one of garam's package repositories.
	ViaSystem bool `json:"viaSystem"`
	// Managed is true when the administrator turned updates in the app
	// off. How they come is the administrator's to say: this PC may take
	// them from no repository.
	Managed bool `json:"managed"`
	// InApp is true when this app can bring its own update
	// (UpdateService.PrepareUpdate). It is false where no launcher started
	// it, or the administrator turned updates in the app off.
	InApp bool `json:"inApp"`
}

// PreparedUpdate is a version that lies whole on this PC, or why none
// does.
type PreparedUpdate struct {
	// Version is empty where there is none to offer.
	Version string `json:"version"`
	// Date is when the release was made, as it was signed.
	Date time.Time `json:"date"`
	// Urgent is why a person is asked not to wait, or empty.
	Urgent string `json:"urgent"`
	// TurnedOn is true once it was pressed: the next start runs it.
	TurnedOn bool `json:"turnedOn"`
	// AsksPassword is true where the version comes as a package, since it
	// changes the system part too: UpdateService.InstallUpdate installs it,
	// for which an administrator is asked for their password.
	AsksPassword bool `json:"asksPassword"`
	// CutsWork is true where a press ends what a bot has in hand.
	CutsWork bool `json:"cutsWork"`
	// Package says why this PC takes the package's update instead, and is
	// empty where it does not.
	Package PackageReason `json:"package"`
}

// PackageReason is why an update of the app comes with the package.
type PackageReason string

// The reasons, which the page puts in words.
const (
	// PackageNone is a release with nothing for an app to take.
	PackageNone PackageReason = "none"
	// PackageSystem needs a newer system part than is installed.
	PackageSystem PackageReason = "system"
	// PackageKey is signed by a key this PC knows as good no more.
	PackageKey PackageReason = "key"
	// PackageRuns is a PC that runs no program from the person's folder.
	PackageRuns PackageReason = "runs"
	// PackageStart is a version that did not start as it was tried here.
	PackageStart PackageReason = "start"
)

// UpdateService checks garam.sh for a release newer than the running
// app, and brings one to this PC. It sends nothing but the requests for
// the list and the files of a release.
type UpdateService struct {
	current string
	sources UpdateSources
	client  *http.Client
	// unreleased is true where garam.sh lists no release of this app, so
	// that a check asks nothing.
	unreleased bool
	// viaSystem answers Update.ViaSystem.
	viaSystem func() bool
	// launcher and bringer bring a version, nil where the app cannot.
	launcher launcherState
	bringer  bringer
	// daemon has the daemon follow the app, nil where it does not.
	daemon *DaemonUpdate
	// cutsWork answers PreparedUpdate.CutsWork, nil for never.
	cutsWork func(ctx context.Context) bool
	// running is the version this app is of, read once as the app starts,
	// since a package's upgrade puts another in its folder. unread is why
	// it could not be read.
	running versions.Manifest
	unread  error
	// preparing holds the service to one download.
	preparing sync.Mutex
}

// launcherState is the launcher as an update asks it (launched.Run).
type launcherState interface {
	State(ctx context.Context) (versions.Report, error)
	TryAgain(ctx context.Context, version string) error
	Brought(ctx context.Context, version string) error
}

// bringer puts a version on this PC (update.Updater).
type bringer interface {
	Bring(ctx context.Context, pc update.PC, version string) (versions.Manifest, error)
	BringPackage(ctx context.Context, pc update.PC, version string) error
	InstallPackage(ctx context.Context, pc update.PC, version string) error
}

// UpdateOption sets one part of the service.
type UpdateOption func(*UpdateService)

// InApp has the app that runs from dir bring its own updates. It is to
// be called as the app starts.
func InApp(launcher launcherState, bringer bringer, dir string) UpdateOption {
	return func(s *UpdateService) {
		s.launcher, s.bringer = launcher, bringer
		s.running, s.unread = versions.ReadManifest(dir)
	}
}

// WithDaemon has the service answer for the daemon's update too.
func WithDaemon(daemon *DaemonUpdate) UpdateOption {
	return func(s *UpdateService) { s.daemon = daemon }
}

// CutsWork has the service tell what a press ends, as cuts answers.
func CutsWork(cuts func(ctx context.Context) bool) UpdateOption {
	return func(s *UpdateService) { s.cutsWork = cuts }
}

// OnSystem tells the service what system it runs on, as runtime.GOOS
// names it. The releases garam.sh lists are Linux packages, so on another
// system a check asks nothing and answers only the running version.
func OnSystem(goos string) UpdateOption {
	return func(s *UpdateService) { s.unreleased = goos != "linux" }
}

// NewUpdateService returns the service for an app of version current,
// reading the list at sources with client. viaSystem says whether the
// system update brings this app's releases; nil is no.
func NewUpdateService(current string, sources UpdateSources, client *http.Client, viaSystem func() bool, options ...UpdateOption) *UpdateService {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if viaSystem == nil {
		viaSystem = func() bool { return false }
	}
	s := &UpdateService{current: current, sources: sources, client: client, viaSystem: viaSystem}
	for _, o := range options {
		o(s)
	}
	return s
}

// Running is the version of this app, empty for a development build. It
// asks nothing of anyone.
func (s *UpdateService) Running() string {
	if _, ok := parseVersion(s.current); !ok {
		return ""
	}
	return s.current
}

// CheckUpdate reads garam.sh's release list and answers whether a newer
// release of the garam package exists. A development build, whose
// version is not a release's, is told nothing.
func (s *UpdateService) CheckUpdate(ctx context.Context) (Update, error) {
	found := Update{Current: s.current, DownloadURL: s.sources.Download}
	current, ok := parseVersion(s.current)
	if !ok {
		found.Current = ""
		return found, nil
	}
	if s.unreleased {
		return found, nil
	}
	releases, err := s.releases(ctx, current)
	if err != nil {
		return found, err
	}
	if len(releases) > 0 {
		found.Latest = releases[0].raw
		found.Available = releases[0].after(current)
	}
	pc, _, err := s.pc(ctx)
	found.ViaSystem, found.Managed = s.viaSystem(), errors.Is(err, errTurnedOff)
	if err == nil {
		found.InApp, found.CurrentDate = true, pc.Running.Date
	} else if !errors.Is(err, errNotInApp) {
		slog.WarnContext(ctx, "the app cannot bring its own update", "error", err)
	}
	return found, nil
}

// releases reads the releases of the garam package that an app of
// version current may move to, the newest first.
func (s *UpdateService) releases(ctx context.Context, current version) ([]version, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.sources.Releases+"/index.json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, errorx.WrapWithCode(err, "update.unreadable", "read the release list", nil, errorx.KindUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errorx.NewWithCode(errorx.KindUnavailable, "update.unreadable", "read the release list: the storage answered "+resp.Status, nil)
	}
	var list struct {
		Releases []struct {
			Version string `json:"version"`
			Files   []struct {
				Product string `json:"product"`
			} `json:"files"`
		} `json:"releases"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReleases)).Decode(&list); err != nil {
		return nil, errorx.WrapWithCode(err, "update.unreadable", "read the release list", nil, errorx.KindUnavailable)
	}
	var found []version
	for _, release := range list.Releases {
		v, ok := parseVersion(release.Version)
		if !ok || !carries(release.Files, "garam") {
			continue
		}
		// A person on a release is told of releases; one on a candidate
		// is told of any later one.
		if current.pre == "" && v.pre != "" {
			continue
		}
		found = append(found, v)
	}
	slices.SortStableFunc(found, func(a, b version) int {
		switch {
		case a.after(b):
			return -1
		case b.after(a):
			return 1
		}
		return 0
	})
	return found, nil
}

// Why the app brings none: no launcher started it, or, as errTurnedOff
// says, the administrator turned updates in the app off.
var (
	errNotInApp  = errorx.New(errorx.KindFailedPrecondition, "this app does not bring its own updates")
	errTurnedOff = errorx.Wrap(errNotInApp, "updates in the app are off on this PC")
)

// pc is this PC as an update has to fit it, and what the launcher says
// of the app.
func (s *UpdateService) pc(ctx context.Context) (update.PC, versions.Report, error) {
	report, err := s.state(ctx)
	if err == nil && !report.Allowed {
		err = errTurnedOff
	}
	if err != nil {
		return update.PC{}, report, err
	}
	err = s.unread
	if err == nil && s.running.Version != s.current {
		err = errorx.New(errorx.KindFailedPrecondition, "the package was replaced as the app started")
	}
	return update.PC{Folder: report.Folder, Running: s.running, SystemPart: report.SystemPart}, report, err
}

// state is what the launcher says, or errNotInApp where none started
// this app.
func (s *UpdateService) state(ctx context.Context) (versions.Report, error) {
	if s.launcher == nil {
		return versions.Report{}, errNotInApp
	}
	report, err := s.launcher.State(ctx)
	if errors.Is(err, launched.ErrNoLauncher) {
		err = errNotInApp
	}
	return report, err
}

// WentBackFrom answers the version that did not start on this PC and in
// whose place this app runs, or "" where that is not so.
func (s *UpdateService) WentBackFrom(ctx context.Context) (string, error) {
	report, err := s.state(ctx)
	if errors.Is(err, errNotInApp) {
		return "", nil
	}
	return report.App.Undone, err
}

// TryAgain has the next start of the app run that version once more. It
// is what a person's press calls.
func (s *UpdateService) TryAgain(ctx context.Context, version string) error {
	if s.launcher == nil {
		return errNotInApp
	}
	return s.launcher.TryAgain(ctx, version)
}

// DaemonWentBackFrom is WentBackFrom of the daemon.
func (s *UpdateService) DaemonWentBackFrom(ctx context.Context) (string, error) {
	report, err := s.state(ctx)
	if errors.Is(err, errNotInApp) {
		return "", nil
	}
	return report.Daemon.Undone, err
}

// TryDaemonAgain has the daemon run that version once more, now. It is
// what a person's press calls.
func (s *UpdateService) TryDaemonAgain(ctx context.Context, version string) error {
	if s.daemon == nil {
		return errNotInApp
	}
	return s.daemon.TryAgain(ctx, version)
}

// PrepareUpdate brings the newest release this app may be followed by
// to this PC, and answers once it lies there whole and has run. Where
// the newest needs one between first, that one is brought. It turns
// nothing on. A download that was cut short goes on at the next call.
func (s *UpdateService) PrepareUpdate(ctx context.Context) (PreparedUpdate, error) {
	s.preparing.Lock()
	defer s.preparing.Unlock()
	prepared, err := s.prepare(ctx)
	if prepared.Version != "" && s.cutsWork != nil {
		prepared.CutsWork = s.cutsWork(ctx)
	}
	return prepared, err
}

// prepare is PrepareUpdate for the one that holds preparing.
func (s *UpdateService) prepare(ctx context.Context) (PreparedUpdate, error) {
	current, ok := parseVersion(s.current)
	pc, report, err := s.pc(ctx)
	if errors.Is(err, errNotInApp) || !ok {
		return PreparedUpdate{}, nil
	}
	if err != nil {
		return PreparedUpdate{}, err
	}
	releases, err := s.releases(ctx, current)
	if err != nil {
		return PreparedUpdate{}, err
	}
	unread := false
	for _, v := range releases {
		if !v.after(current) {
			break
		}
		if !report.App.Offers(v.raw) {
			continue
		}
		if versions.Compare(v.raw, report.Package) <= 0 {
			// The package brought one already, which the next start runs.
			return PreparedUpdate{Version: report.Package, TurnedOn: true}, nil
		}
		m, err := s.bringer.Bring(ctx, pc, v.raw)
		switch {
		case err == nil:
			if err := s.launcher.Brought(ctx, m.Version); err != nil {
				slog.WarnContext(ctx, "the downloads before this one stay", "error", err)
			}
			return PreparedUpdate{Version: m.Version, Date: m.Date, Urgent: m.Urgent, TurnedOn: report.App.On == m.Version}, nil
		case errors.Is(err, update.ErrBetween):
			continue
		case errors.Is(err, update.ErrNone):
			unread = true
			continue
		case errors.Is(err, update.ErrSystemPart):
			err = s.bringer.BringPackage(ctx, pc, v.raw)
			if err == nil {
				return PreparedUpdate{Version: v.raw, Date: m.Date, Urgent: m.Urgent, AsksPassword: true}, nil
			}
			if errors.Is(err, update.ErrNone) {
				err = fmt.Errorf("%w: %w", update.ErrSystemPart, err)
			}
		}
		if why := packageReason(err); why != "" {
			slog.WarnContext(ctx, "the update comes with the package", "version", v.raw, "error", err)
			return PreparedUpdate{Version: v.raw, Package: why}, nil
		}
		return PreparedUpdate{}, err
	}
	if unread {
		return PreparedUpdate{Version: releases[0].raw, Package: PackageNone}, nil
	}
	return PreparedUpdate{}, nil
}

// InstallUpdate installs the package of a version that PrepareUpdate
// answered AsksPassword for. The package's scripts start the daemon
// again, and the app stays as it is until ChangeService changes it. It
// is what a person's press calls.
func (s *UpdateService) InstallUpdate(ctx context.Context, version string) error {
	s.preparing.Lock()
	defer s.preparing.Unlock()
	pc, report, err := s.pc(ctx)
	if err != nil {
		return err
	}
	if versions.Compare(version, report.Package) <= 0 {
		return nil
	}
	return s.bringer.InstallPackage(ctx, pc, version)
}

func packageReason(err error) PackageReason {
	switch {
	case errors.Is(err, update.ErrSystemPart):
		return PackageSystem
	case errors.Is(err, update.ErrKey):
		return PackageKey
	case errors.Is(err, update.ErrBarred):
		return PackageRuns
	case errors.Is(err, update.ErrRuns):
		return PackageStart
	}
	return ""
}

func carries(files []struct {
	Product string `json:"product"`
}, product string) bool {
	for _, f := range files {
		if f.Product == product {
			return true
		}
	}
	return false
}

// version is a release's number as ADR-0157 forms it: X.Y.Z with, until
// launch, a -dev.N or -rc.N after it.
type version struct {
	raw  string
	core [3]int
	pre  string // "", "dev" or "rc"
	preN int
}

var versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:-(dev|rc)\.([1-9]\d*))?$`)

func parseVersion(s string) (version, bool) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	v := version{raw: s, pre: m[4]}
	for i := range v.core {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return version{}, false
		}
		v.core[i] = n
	}
	if m[5] != "" {
		v.preN, _ = strconv.Atoi(m[5])
	}
	return v, true
}

// rank orders what follows the number: dev before rc before the release.
func (v version) rank() int {
	switch v.pre {
	case "dev":
		return 0
	case "rc":
		return 1
	}
	return 2
}

// after reports whether v is a later release than o.
func (v version) after(o version) bool {
	for i := range v.core {
		if v.core[i] != o.core[i] {
			return v.core[i] > o.core[i]
		}
	}
	if v.rank() != o.rank() {
		return v.rank() > o.rank()
	}
	return v.preN > o.preN
}
