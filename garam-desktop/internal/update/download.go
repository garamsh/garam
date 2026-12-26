package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/garamsh/garam/lib/versions"
)

// maxSmall bounds an update.json and its signatures.
const maxSmall = 1 << 20

// get asks for a file of a release, from a byte on. The answer brings
// something every stall or ends.
func (u *Updater) get(ctx context.Context, version, name string, from int64) (*http.Response, error) {
	ctx, cancel := context.WithCancel(ctx)
	quiet := time.AfterFunc(u.stall, cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.address(version, name), nil)
	if err != nil {
		cancel()
		return nil, err
	}
	// The sizes and hashes are of the file as it was published.
	req.Header.Set("Accept-Encoding", "identity")
	if from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	resp, err := u.client.Do(req)
	if err != nil {
		quiet.Stop()
		cancel()
		return nil, fmt.Errorf("%w: %w", ErrDownload, err)
	}
	resp.Body = &watched{resp.Body, quiet, u.stall, cancel}
	return resp, nil
}

// watched is an answer's body that its quiet timer ends.
type watched struct {
	io.ReadCloser
	quiet  *time.Timer
	stall  time.Duration
	cancel func()
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.ReadCloser.Read(p)
	if n > 0 {
		w.quiet.Reset(w.stall)
	}
	return n, err
}

func (w *watched) Close() error {
	w.quiet.Stop()
	defer w.cancel()
	return w.ReadCloser.Close()
}

func (u *Updater) small(ctx context.Context, version, name string) ([]byte, error) {
	resp, err := u.get(ctx, version, name, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s", ErrNone, name)
	default:
		return nil, fmt.Errorf("%w: %s answered %s", ErrDownload, name, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSmall+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDownload, err)
	}
	if len(raw) > maxSmall {
		return nil, fmt.Errorf("%w: %s is too long", ErrRefused, name)
	}
	return raw, nil
}

// download has the archive lie whole at path, going on from what an
// earlier try left there. ErrDownload keeps what came for the next.
func (u *Updater) download(ctx context.Context, version string, a versions.Archive, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // under the person's folder of versions
	if err != nil {
		return written(err)
	}
	err = u.fill(ctx, f, version, a)
	if err == nil {
		err = holds(f, a)
	}
	return errors.Join(err, written(f.Close()))
}

func (u *Updater) fill(ctx context.Context, f *os.File, version string, a versions.Archive) error {
	have, err := f.Seek(0, io.SeekEnd)
	if err != nil || have == a.Size {
		return written(err)
	}
	if have > a.Size {
		have = 0
	}
	resp, err := u.get(ctx, version, a.Name, have)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch from := fmt.Sprintf("bytes %d-%d/%d", have, a.Size-1, a.Size); {
	case resp.StatusCode == http.StatusOK:
		have = 0
	case resp.StatusCode == http.StatusPartialContent && resp.Header.Get("Content-Range") == from:
	case resp.StatusCode == http.StatusPartialContent, resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		// It is no longer the file that was begun.
		return fmt.Errorf("%w: it answered %s for %s", ErrRefused, resp.Header.Get("Content-Range"), from)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: %s", ErrNone, a.Name)
	default:
		return fmt.Errorf("%w: %s answered %s", ErrDownload, a.Name, resp.Status)
	}
	if err := f.Truncate(have); err != nil {
		return written(err)
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return written(err)
	}
	to := &disk{f: f}
	n, err := io.Copy(to, io.LimitReader(resp.Body, a.Size-have+1))
	switch {
	case to.err != nil:
		return written(to.err)
	case have+n > a.Size:
		return fmt.Errorf("%w: its archive is longer than %d bytes", ErrRefused, a.Size)
	case err != nil:
		return fmt.Errorf("%w: %w", ErrDownload, err)
	case have+n < a.Size:
		return fmt.Errorf("%w: %d of %d bytes came", ErrDownload, have+n, a.Size)
	}
	return nil
}

// disk keeps the error of a write apart from one of the network.
type disk struct {
	f   *os.File
	err error
}

func (d *disk) Write(p []byte) (int, error) {
	n, err := d.f.Write(p)
	d.err = err
	return n, err
}

// holds hashes the whole archive, also what an earlier try brought.
func holds(f *os.File, a versions.Archive) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != a.SHA256 {
		return fmt.Errorf("%w: its archive has another SHA-256", ErrRefused)
	}
	return nil
}
