package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/garamsh/garam/lib/errorx"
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
	// Latest is the newest release of the garam package this app may
	// move to; empty when garam.sh lists none.
	Latest string `json:"latest"`
	// Available is true when Latest is newer than Current.
	Available bool `json:"available"`
	// DownloadURL is the page that offers the release and shows the key
	// its packages are checked against.
	DownloadURL string `json:"downloadUrl"`
	// ViaSystem is true when this PC takes the app's updates from one of
	// garam's package repositories, so the system update brings them.
	ViaSystem bool `json:"viaSystem"`
}

// UpdateService checks garam.sh for a release newer than the running
// app. It sends nothing but the request for the list.
type UpdateService struct {
	current string
	sources UpdateSources
	client  *http.Client
	// viaSystem answers Update.ViaSystem.
	viaSystem func() bool
}

// NewUpdateService returns the service for an app of version current,
// reading the list at sources with client. viaSystem says whether the
// system update brings this app's releases; nil is no.
func NewUpdateService(current string, sources UpdateSources, client *http.Client, viaSystem func() bool) *UpdateService {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if viaSystem == nil {
		viaSystem = func() bool { return false }
	}
	return &UpdateService{current: current, sources: sources, client: client, viaSystem: viaSystem}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.sources.Releases+"/index.json", nil)
	if err != nil {
		return found, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return found, errorx.WrapWithCode(err, "update.unreadable", "read the release list", nil, errorx.KindUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return found, errorx.NewWithCode(errorx.KindUnavailable, "update.unreadable", "read the release list: the storage answered "+resp.Status, nil)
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
		return found, errorx.WrapWithCode(err, "update.unreadable", "read the release list", nil, errorx.KindUnavailable)
	}
	var best version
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
		if best.raw == "" || v.after(best) {
			best = v
		}
	}
	found.Latest = best.raw
	found.ViaSystem = s.viaSystem()
	found.Available = best.raw != "" && best.after(current)
	return found, nil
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
