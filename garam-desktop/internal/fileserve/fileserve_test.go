package fileserve_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/fileserve"
)

const app = "wails://localhost"

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

type content struct{ *bytes.Reader }

func (content) Close() error { return nil }

func file(kind string) fileserve.File {
	return fileserve.File{Name: "보고서.bin", Type: kind, ETag: "v1", Open: func(context.Context) (io.ReadSeekCloser, error) {
		return content{bytes.NewReader([]byte("0123456789"))}, nil
	}}
}

func listen(t *testing.T, now func() time.Time) *fileserve.Server {
	t.Helper()
	s, err := fileserve.Listen(app, now)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, s.Close()) })
	return s
}

func do(t *testing.T, method, address, body string, headers ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	require.NoError(t, err)
	for i := 0; i < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
			continue
		}
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { assert.NoError(t, res.Body.Close()) }()
	got, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res, string(got)
}

func TestRead_CarriesTheHeadersOfADownload(t *testing.T) {
	s := listen(t, time.Now)
	for kind, answered := range map[string]string{
		"image/png":       "image/png",
		"application/pdf": "application/pdf",
		"video/webm":      "video/webm",
		"text/html":       "application/octet-stream",
		"image/svg+xml":   "application/octet-stream",
		"text/plain":      "application/octet-stream",
	} {
		res, body := do(t, http.MethodGet, s.Read(file(kind)), "")
		assert.Equal(t, http.StatusOK, res.StatusCode, kind)
		assert.Equal(t, "0123456789", body, kind)
		assert.Equal(t, answered, res.Header.Get("Content-Type"), kind)
		assert.Equal(t, "attachment; filename*=utf-8''%EB%B3%B4%EA%B3%A0%EC%84%9C.bin", res.Header.Get("Content-Disposition"))
		assert.Equal(t, "sandbox", res.Header.Get("Content-Security-Policy"))
		assert.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
		assert.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		assert.Equal(t, `"v1"`, res.Header.Get("ETag"))
	}
}

func TestRead_ExposesTheRangeHeadersToTheAppAlone(t *testing.T) {
	s := listen(t, time.Now)
	address := s.Read(file("application/pdf"))
	const exposed = "Accept-Ranges, Content-Length, Content-Range, ETag"
	for _, c := range []struct {
		ranges, contentRange, body string
		status                     int
	}{
		{"", "", "0123456789", http.StatusOK},
		{"bytes=2-5", "bytes 2-5/10", "2345", http.StatusPartialContent},
		{"bytes=20-", "bytes */10", "", http.StatusRequestedRangeNotSatisfiable},
		// Several ranges are answered with the whole file.
		{"bytes=0-1,4-5", "", "0123456789", http.StatusOK},
	} {
		res, body := do(t, http.MethodGet, address, "", "Origin", app, "Range", c.ranges)
		assert.Equal(t, c.status, res.StatusCode, c.ranges)
		assert.Equal(t, c.contentRange, res.Header.Get("Content-Range"), c.ranges)
		if c.status == http.StatusRequestedRangeNotSatisfiable {
			assert.Equal(t, "no-store", res.Header.Get("Cache-Control"), c.ranges)
		} else {
			assert.Equal(t, c.body, body, c.ranges)
		}
		assert.Equal(t, app, res.Header.Get("Access-Control-Allow-Origin"), c.ranges)
		assert.Equal(t, exposed, res.Header.Get("Access-Control-Expose-Headers"), c.ranges)

		other, _ := do(t, http.MethodGet, address, "", "Origin", "null", "Range", c.ranges)
		assert.Empty(t, other.Header.Get("Access-Control-Allow-Origin"), c.ranges)
		assert.Empty(t, other.Header.Get("Access-Control-Expose-Headers"), c.ranges)
	}
}

func TestRead_AnswersTheRangePreflightOfTheAppAlone(t *testing.T) {
	s := listen(t, time.Now)
	address := s.Read(file("application/pdf"))

	res, _ := do(t, http.MethodOptions, address, "", "Origin", app,
		"Access-Control-Request-Method", "GET", "Access-Control-Request-Headers", "range,if-range")
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
	assert.Equal(t, app, res.Header.Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "GET, HEAD", res.Header.Get("Access-Control-Allow-Methods"))
	assert.Equal(t, "Range, If-Range", res.Header.Get("Access-Control-Allow-Headers"))

	other, _ := do(t, http.MethodOptions, address, "", "Origin", "null",
		"Access-Control-Request-Method", "GET", "Access-Control-Request-Headers", "range")
	assert.Empty(t, other.Header.Get("Access-Control-Allow-Origin"))
	assert.Empty(t, other.Header.Get("Access-Control-Allow-Headers"))
}

func TestView_FramesHTMLAndSVGUnderTheirPolicy(t *testing.T) {
	s := listen(t, time.Now)
	for kind, answered := range map[string]string{
		"text/html":     "text/html; charset=utf-8",
		"image/svg+xml": "image/svg+xml",
	} {
		address, err := s.View(file(kind))
		require.NoError(t, err)
		res, _ := do(t, http.MethodGet, address, "", "Origin", app)
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, answered, res.Header.Get("Content-Type"))
		assert.Equal(t, "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; "+
			"style-src 'unsafe-inline'; img-src data: blob:; font-src data: blob:; media-src data: blob:; "+
			"connect-src 'none'; frame-src 'none'; form-action 'none'; base-uri 'none'; webrtc 'block'",
			res.Header.Get("Content-Security-Policy"))
		assert.Equal(t, "no-referrer", res.Header.Get("Referrer-Policy"))
		assert.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
		assert.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
		assert.Equal(t, "off", res.Header.Get("X-DNS-Prefetch-Control"))
		assert.Empty(t, res.Header.Get("Access-Control-Allow-Origin"), "a view address is read by no script")
	}
	_, err := s.View(file("image/png"))
	assert.ErrorIs(t, err, fileserve.ErrNotViewable)
}

func TestSend_TakesTheAppsOriginAlone(t *testing.T) {
	s := listen(t, time.Now)
	var taken []string
	address := s.Send("", 4, func(_ context.Context, r io.Reader) error {
		body, err := io.ReadAll(r)
		if err == nil {
			taken = append(taken, string(body))
		}
		return err
	})
	for _, origin := range []string{"", "null", "http://evil.example"} {
		res, _ := do(t, http.MethodPut, address, "abcd", "Origin", origin)
		assert.Equal(t, http.StatusForbidden, res.StatusCode, origin)
	}
	preflight, _ := do(t, http.MethodOptions, address, "", "Origin", app)
	assert.Equal(t, "PUT", preflight.Header.Get("Access-Control-Allow-Methods"))
	long, _ := do(t, http.MethodPut, address, "abcde", "Origin", app)
	assert.Equal(t, http.StatusRequestEntityTooLarge, long.StatusCode)
	read, _ := do(t, http.MethodGet, address, "", "Origin", app)
	assert.Equal(t, http.StatusMethodNotAllowed, read.StatusCode)
	res, _ := do(t, http.MethodPut, address, "abcd", "Origin", app)
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
	assert.Equal(t, []string{"abcd"}, taken)
}

func TestPort_AnswersItsOwnHostAndAddressesAlone(t *testing.T) {
	s := listen(t, time.Now)
	address := s.Read(file("image/png"))
	port := address[strings.LastIndex(s.Origin(), ":"):strings.Index(address, "/f/")]

	own, _ := do(t, http.MethodGet, address, "")
	assert.Equal(t, http.StatusOK, own.StatusCode)
	named, _ := do(t, http.MethodGet, address, "", "Host", "localhost"+port)
	assert.Equal(t, http.StatusForbidden, named.StatusCode)
	assert.Equal(t, "sandbox", named.Header.Get("Content-Security-Policy"))
	for _, path := range []string{"/", "/f/", "/f/unknown"} {
		res, _ := do(t, http.MethodGet, s.Origin()+path, "")
		assert.Equal(t, http.StatusNotFound, res.StatusCode, path)
		assert.Equal(t, "sandbox", res.Header.Get("Content-Security-Policy"), path)
	}
}

func TestPort_LetsAnAddressLapse(t *testing.T) {
	c := &clock{now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}
	s := listen(t, c.Now)
	read := s.Read(file("video/mp4"))
	view, err := s.View(file("text/html"))
	require.NoError(t, err)
	status := func(address string) int {
		res, _ := do(t, http.MethodGet, address, "")
		return res.StatusCode
	}

	c.now = c.now.Add(59 * time.Second)
	assert.Equal(t, http.StatusOK, status(view))
	c.now = c.now.Add(2 * time.Second)
	assert.Equal(t, http.StatusNotFound, status(view), "a view lasts a minute from when it is given")

	// Use keeps a read address, past an hour from when it was given.
	for range 3 {
		c.now = c.now.Add(50 * time.Minute)
		assert.Equal(t, http.StatusOK, status(read))
	}
	c.now = c.now.Add(61 * time.Minute)
	assert.Equal(t, http.StatusNotFound, status(read))
}

// A refused request extends nothing, and an accepted one does.
func TestPort_ARefusedRequestDoesNotKeepAnAddress(t *testing.T) {
	c := &clock{now: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}
	s := listen(t, c.Now)
	refused, used := s.Read(file("video/mp4")), s.Read(file("video/mp4"))

	c.now = c.now.Add(50 * time.Minute)
	res, _ := do(t, http.MethodPost, refused, "")
	assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	res, _ = do(t, http.MethodGet, refused, "", "Range", "bytes=20-")
	assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, res.StatusCode)
	res, _ = do(t, http.MethodOptions, refused, "", "Origin", app)
	assert.Equal(t, http.StatusNoContent, res.StatusCode)
	res, _ = do(t, http.MethodGet, used, "")
	assert.Equal(t, http.StatusOK, res.StatusCode)

	c.now = c.now.Add(20 * time.Minute)
	res, _ = do(t, http.MethodGet, refused, "")
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	res, _ = do(t, http.MethodGet, used, "")
	assert.Equal(t, http.StatusOK, res.StatusCode)
}

func TestPort_AnAddressOfAFileThatIsGoneEnds(t *testing.T) {
	s := listen(t, time.Now)
	gone := true
	f := file("image/png")
	open := f.Open
	f.Open = func(ctx context.Context) (io.ReadSeekCloser, error) {
		if gone {
			return nil, fileserve.ErrGone
		}
		return open(ctx)
	}
	address := s.Read(f)

	res, _ := do(t, http.MethodGet, address, "")
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	gone = false
	res, _ = do(t, http.MethodGet, address, "")
	assert.Equal(t, http.StatusNotFound, res.StatusCode, "ended, whatever the file does later")
}

func TestPort_SigningOutEndsTheOrganizationsAddresses(t *testing.T) {
	s := listen(t, time.Now)
	theirs := file("image/png")
	theirs.Space = "org-1"
	mine, shared := s.Read(file("image/png")), s.Read(theirs)
	send := s.Send("org-1", 4, func(context.Context, io.Reader) error { return nil })

	s.EndOrganizations()

	for address, status := range map[string]int{mine: http.StatusOK, shared: http.StatusNotFound} {
		res, _ := do(t, http.MethodGet, address, "")
		assert.Equal(t, status, res.StatusCode)
	}
	res, _ := do(t, http.MethodPut, send, "abcd", "Origin", app)
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
}

func TestSend_TakesOneRequestAtATimeAndSaysWhyItRefused(t *testing.T) {
	s := listen(t, time.Now)
	arrived, release := make(chan struct{}), make(chan struct{})
	address := s.Send("", 4, func(context.Context, io.Reader) error {
		arrived <- struct{}{}
		<-release
		return &fileserve.Refusal{Status: http.StatusTooManyRequests, Code: "cowork.files_full", Left: 7}
	})
	first := make(chan string)
	go func() {
		_, body := do(t, http.MethodPut, address, "abcd", "Origin", app)
		first <- body
	}()
	<-arrived

	res, _ := do(t, http.MethodPut, address, "abcd", "Origin", app)
	assert.Equal(t, http.StatusConflict, res.StatusCode)

	close(release)
	assert.JSONEq(t, `{"status":429,"code":"cowork.files_full","left":7}`, <-first)
}
