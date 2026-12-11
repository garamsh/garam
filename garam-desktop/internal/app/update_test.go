package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
			got, err := NewUpdateService(tc.current, url, nil).CheckUpdate(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got.Latest != tc.latest || got.Available != tc.available {
				t.Fatalf("got latest %q available %v, want %q %v", got.Latest, got.Available, tc.latest, tc.available)
			}
			if got.DownloadURL != DownloadURL {
				t.Fatalf("download url %q", got.DownloadURL)
			}
		})
	}
}

func TestCheckUpdateIgnoresOtherProducts(t *testing.T) {
	url := serve(t, http.StatusOK, `{"releases":[{"version":"9.0.0","files":[{"product":"mvmd"}]}]}`)
	got, err := NewUpdateService("0.1.0", url, nil).CheckUpdate(context.Background())
	if err != nil || got.Available || got.Latest != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCheckUpdateAsksNothingOfADevelopmentBuild(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	for _, current := range []string{"", "0.0.0-dev", "garbage"} {
		got, err := NewUpdateService(current, server.URL, nil).CheckUpdate(context.Background())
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
			_, err := NewUpdateService("0.1.0", serve(t, tc.status, tc.body), nil).CheckUpdate(context.Background())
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
