package pinfetch_test

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

func sha(body string) string {
	sum := sha256.Sum256([]byte(body))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// served answers /file with body and everything else with 404.
func served(t *testing.T, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/file" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestDownload(t *testing.T) {
	address := served(t, "the file")
	sum512 := sha512.Sum512([]byte("the file"))
	for name, tc := range map[string]struct {
		path   string
		limit  int64
		digest string
		want   error
	}{
		"sha256":           {path: "/file", limit: 8, digest: sha("the file")},
		"sha512":           {path: "/file", limit: 8, digest: "sha512:" + hex.EncodeToString(sum512[:])},
		"another file":     {path: "/file", limit: 8, digest: sha("the fill"), want: pinfetch.ErrUnverified},
		"over the limit":   {path: "/file", limit: 7, digest: sha("the file"), want: pinfetch.ErrUnverified},
		"no such address":  {path: "/gone", limit: 8, digest: sha("the file"), want: pinfetch.ErrFetch},
		"under the digest": {path: "/file", limit: 100, digest: sha("the"), want: pinfetch.ErrUnverified},
	} {
		t.Run(name, func(t *testing.T) {
			digest, err := pinfetch.ParseDigest(tc.digest)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			var told int64
			err = pinfetch.Download(t.Context(), http.DefaultClient, address+tc.path, &got, tc.limit, digest,
				func(n int64) { told = n })
			if !errors.Is(err, tc.want) {
				t.Fatalf("Download = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (got.String() != "the file" || told != 8) {
				t.Fatalf("wrote %q and told %d", got.String(), told)
			}
			if int64(got.Len()) > tc.limit+1 {
				t.Fatalf("wrote %d bytes past a limit of %d", got.Len(), tc.limit)
			}
		})
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, syscall.ENOSPC }

// A disk with no room is not a network that failed.
func TestCopyTellsTheDiskFromTheNetwork(t *testing.T) {
	_, err := pinfetch.Copy(fullDisk{}, strings.NewReader("x"))
	if !errors.Is(err, syscall.ENOSPC) || errors.Is(err, pinfetch.ErrFetch) {
		t.Fatalf("Copy = %v", err)
	}
}

func TestParseDigestRefuses(t *testing.T) {
	for _, bad := range []string{"", "sha256:", "sha256:abcd", "md5:" + strings.Repeat("0", 32), sha("x") + "0"} {
		if _, err := pinfetch.ParseDigest(bad); err == nil {
			t.Errorf("ParseDigest(%q) accepted it", bad)
		}
	}
}

func TestInsideRefusesEveryWayOut(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "../a", "a/../../b", "/etc/passwd"} {
		if got, err := pinfetch.Inside(bad); !errors.Is(err, pinfetch.ErrUnverified) {
			t.Errorf("Inside(%q) = %q, %v", bad, got, err)
		}
	}
	if got, err := pinfetch.Inside("a/b/"); err != nil || got != "a/b" {
		t.Errorf("Inside = %q, %v", got, err)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	for name, size := range map[string]int64{"short": 4, "long": 2} {
		err := pinfetch.Write(filepath.Join(dir, name), 0o600, strings.NewReader("abc"), size)
		if !errors.Is(err, pinfetch.ErrUnverified) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A link where the file would go is not written through.
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := pinfetch.Write(filepath.Join(dir, "link"), 0o600, strings.NewReader("abc"), 3); err == nil {
		t.Error("wrote through a link")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Error("the link's target was made")
	}
}

func TestPlaceAndPrune(t *testing.T) {
	dir := t.TempDir()
	for _, folder := range []string{"1", "2", "3", "staging", "other"} {
		if err := os.MkdirAll(filepath.Join(dir, folder, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := pinfetch.Place(dir, filepath.Join(dir, "staging"), filepath.Join(dir, "3")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "3", "staging")); err != nil {
		t.Fatalf("the new folder is not in place: %v", err)
	}
	err := pinfetch.Prune(dir,
		func(name string) bool { return name != "other" },
		func(version string) bool { return version != "1" })
	if err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range left {
		names = append(names, entry.Name())
	}
	if strings.Join(names, " ") != "2 3 other" {
		t.Fatalf("left %v", names)
	}
}

// A version whose removal breaks off is left under no version's name.
func TestPruneLeavesNoHalfVersion(t *testing.T) {
	dir := t.TempDir()
	locked := filepath.Join(dir, "1", "locked")
	if err := os.MkdirAll(filepath.Join(locked, "file"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		held, _ := filepath.Glob(filepath.Join(dir, ".old-*", "old", "locked"))
		for _, folder := range append(held, locked) {
			_ = os.Chmod(folder, 0o700)
		}
	})
	err := pinfetch.Prune(dir, func(name string) bool { return name == "1" }, func(string) bool { return false })
	if err == nil {
		t.Skip("this user removes what it may not write")
	}
	if _, err := os.Lstat(filepath.Join(dir, "1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the version is still there: %v", err)
	}
}

func TestARedirectStaysOnTLS(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer secure.Close()
	client := secure.Client()
	client.CheckRedirect = pinfetch.HTTPSOnly
	digest, err := pinfetch.ParseDigest(sha("x"))
	if err != nil {
		t.Fatal(err)
	}
	err = pinfetch.Download(t.Context(), client, secure.URL, io.Discard, 1, digest, nil)
	if !errors.Is(err, pinfetch.ErrFetch) {
		t.Fatalf("Download = %v", err)
	}
}
