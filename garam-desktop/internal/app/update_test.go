package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const list = `{"releases":[
 {"version":"0.2.0-rc.1","prerelease":true,"files":[{"product":"garam"}]},
 {"version":"0.1.1","prerelease":false,"files":[{"product":"garam"}]},
 {"version":"0.1.0","prerelease":false,"files":[{"product":"garam"}]},
 {"version":"0.9.0","prerelease":false,"files":[{"product":"mvmd"}]}
]}`

func serve(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func sources(releases string) UpdateSources {
	return UpdateSources{Releases: releases, Download: "https://example.test/download"}
}

func TestCheckUpdateReadsTheIndexUnderTheConfiguredAddress(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(list))
	}))
	t.Cleanup(server.Close)
	if _, err := NewUpdateService("0.1.0", sources(server.URL+"/garam"), nil, nil).CheckUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if path != "/garam/index.json" {
		t.Fatalf("read %q", path)
	}
}

func TestUpdateSourcesFromEnvironment(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	got, err := UpdateSourcesFromEnvironment(env(nil))
	if err != nil || got.Releases != DefaultReleasesURL || got.Download != DefaultDownloadURL {
		t.Fatalf("defaults: %+v, %v", got, err)
	}
	got, err = UpdateSourcesFromEnvironment(env(map[string]string{
		"GARAM_RELEASES_URL": "https://dl.example.test/garam/",
		"GARAM_DOWNLOAD_URL": "https://example.test/get",
	}))
	if err != nil || got.Releases != "https://dl.example.test/garam" || got.Download != "https://example.test/get" {
		t.Fatalf("set: %+v, %v", got, err)
	}
	for _, bad := range []string{"dl.example.test", "ftp://x/y", "https://"} {
		if _, err := UpdateSourcesFromEnvironment(env(map[string]string{"GARAM_RELEASES_URL": bad})); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestCheckUpdate(t *testing.T) {
	url := serve(t, http.StatusOK, list)
	for _, tc := range []struct {
		name, current, latest string
		available             bool
	}{
		{"a release is told of the newer release", "0.1.0", "0.1.1", true},
		{"up to date, a candidate is not offered to a release", "0.1.1", "0.1.1", false},
		{"ahead of the list", "0.3.0", "0.1.1", false},
		{"a dev build is told of the candidate", "0.2.0-dev.1", "0.2.0-rc.1", true},
		{"an earlier candidate is told of the next candidate", "0.1.1-rc.1", "0.2.0-rc.1", true},
		{"a candidate is told of its release", "0.1.0-rc.1", "0.2.0-rc.1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewUpdateService(tc.current, sources(url), nil, nil).CheckUpdate(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Latest != tc.latest || got.Available != tc.available {
				t.Fatalf("got latest %q available %v, want %q %v", got.Latest, got.Available, tc.latest, tc.available)
			}
			if got.DownloadURL != "https://example.test/download" {
				t.Fatalf("download url %q", got.DownloadURL)
			}
		})
	}
}

// 0.2.0 is above 0.1.6 (ADR-0443). Only a PC on a pre-release is told of
// a pre-release.
func TestCheckUpdateTakesTheNextMinorLine(t *testing.T) {
	development := `{"releases":[
 {"version":"0.2.0-dev.1","prerelease":true,"files":[{"product":"garam"}]},
 {"version":"0.1.6","prerelease":false,"files":[{"product":"garam"}]}
]}`
	released := `{"releases":[
 {"version":"0.1.6","prerelease":false,"files":[{"product":"garam"}]},
 {"version":"0.2.0","prerelease":false,"files":[{"product":"garam"}]},
 {"version":"0.2.0-dev.1","prerelease":true,"files":[{"product":"garam"}]}
]}`
	for _, tc := range []struct{ list, current, latest string }{
		{development, "0.1.5-dev.7", "0.2.0-dev.1"},
		{development, "0.1.5", "0.1.6"},
		{released, "0.1.5", "0.2.0"},
		{released, "0.1.6", "0.2.0"},
		{released, "0.2.0-dev.1", "0.2.0"},
	} {
		got, err := NewUpdateService(tc.current, sources(serve(t, http.StatusOK, tc.list)), nil, nil).CheckUpdate(context.Background())
		if err != nil || !got.Available || got.Latest != tc.latest {
			t.Fatalf("from %s: got %+v, %v, want %s", tc.current, got, err, tc.latest)
		}
	}
}

func TestCheckUpdateSaysTheSystemUpdateBringsIt(t *testing.T) {
	url := serve(t, http.StatusOK, list)
	for _, via := range []bool{true, false} {
		got, err := NewUpdateService("0.1.0", sources(url), nil, func() bool { return via }).CheckUpdate(context.Background())
		if err != nil || got.ViaSystem != via {
			t.Fatalf("got %+v, %v, want via system %v", got, err, via)
		}
	}
}

func TestCheckUpdateAsksNothingOffLinux(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(list))
	}))
	t.Cleanup(server.Close)
	for _, goos := range []string{"darwin", "windows"} {
		got, err := NewUpdateService("0.1.0", sources(server.URL), nil, nil, OnSystem(goos)).CheckUpdate(context.Background())
		if err != nil || got.Available || got.Latest != "" || got.Current != "0.1.0" || asked.Load() != 0 {
			t.Fatalf("%s: got %+v, %v after %d requests", goos, got, err, asked.Load())
		}
	}
	if _, err := NewUpdateService("0.1.0", sources(server.URL), nil, nil, OnSystem("linux")).CheckUpdate(context.Background()); err != nil || asked.Load() != 1 {
		t.Fatalf("linux: %v after %d requests", err, asked.Load())
	}
}

func TestCheckUpdateIgnoresOtherProducts(t *testing.T) {
	url := serve(t, http.StatusOK, `{"releases":[{"version":"9.0.0","files":[{"product":"mvmd"}]}]}`)
	got, err := NewUpdateService("0.1.0", sources(url), nil, nil).CheckUpdate(context.Background())
	if err != nil || got.Available || got.Latest != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCheckUpdateAsksNothingOfADevelopmentBuild(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	for _, current := range []string{"", "0.0.0-dev", "garbage"} {
		got, err := NewUpdateService(current, sources(server.URL), nil, nil).CheckUpdate(context.Background())
		if err != nil || got.Available || got.Current != "" {
			t.Fatalf("%q: got %+v, %v", current, got, err)
		}
	}
	if called {
		t.Fatal("a development build asked garam.sh")
	}
}

func TestCheckUpdateRefusesWhatItCannotRead(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"unavailable": {http.StatusServiceUnavailable, `{"error":"x"}`, "503"},
		"not json":    {http.StatusOK, "<html>", "release list"},
		"too big":     {http.StatusOK, `{"releases":[` + strings.Repeat(" ", maxReleases), "release list"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewUpdateService("0.1.0", sources(serve(t, tc.status, tc.body)), nil, nil).CheckUpdate(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestVersionOrder(t *testing.T) {
	order := []string{"0.1.0-dev.2", "0.1.0-rc.1", "0.1.0-rc.10", "0.1.0", "0.1.1", "0.2.0-dev.1", "1.0.0"}
	for i := 1; i < len(order); i++ {
		a, _ := parseVersion(order[i-1])
		b, _ := parseVersion(order[i])
		if !b.after(a) || a.after(b) {
			t.Fatalf("%s should come after %s", order[i], order[i-1])
		}
	}
	for _, bad := range []string{"", "1.0", "v1.0.0", "1.0.0-beta.1", "1.0.0-rc.0"} {
		if _, ok := parseVersion(bad); ok {
			t.Fatalf("%q parsed", bad)
		}
	}
}

func TestUpdateService_Running(t *testing.T) {
	t.Parallel()
	for version, want := range map[string]string{"0.1.0": "0.1.0", "dev": "", "": ""} {
		// A list that is nowhere, which a request would fail on.
		s := NewUpdateService(version, UpdateSources{}, nil, nil)
		if got := s.Running(); got != want {
			t.Errorf("Running() of %q = %q, want %q", version, got, want)
		}
	}
}
