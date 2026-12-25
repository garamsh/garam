package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// guestClient calls one run's helper on its socket.
type guestClient struct {
	socket string
	http   *http.Client
}

func newGuestClient(socket string) *guestClient {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}

	return &guestClient{socket: socket, http: &http.Client{Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}}}
}

// call sends one request to the helper and answers its response, which the caller closes.
func (c *guestClient) call(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Response, error) {
	u := url.URL{Scheme: "http", Host: "guest", Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}

	return c.http.Do(req)
}

func (c *guestClient) ready(ctx context.Context) error {
	res, err := c.call(ctx, http.MethodGet, "/ready", nil, nil)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("the helper answered %s", res.Status)
	}

	return nil
}

func (c *guestClient) stop(ctx context.Context, grace time.Duration) error {
	res, err := c.call(ctx, http.MethodPost, "/stop", url.Values{"grace": {grace.String()}}, nil)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		return fmt.Errorf("the helper answered %s", res.Status)
	}

	return nil
}

// failure turns a response the helper refused into an error with its text.
func failure(res *http.Response, what string) error {
	text, _ := io.ReadAll(io.LimitReader(res.Body, 4096))

	return fmt.Errorf("%s: the helper answered %s: %s", what, res.Status, bytes.TrimSpace(text))
}

// Exec runs one command in the workspace through its helper (EXEC-1, EXEC-2). A command that
// outlives req.Timeout is ended, and is an error, not a result.
func (p *Provider) Exec(ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	if len(req.Command) == 0 {
		return v1alpha1.ExecResult{}, fmt.Errorf("%w: no command", v1alpha1.ErrInvalid)
	}
	_, proc, err := p.running(name)
	if err != nil {
		return v1alpha1.ExecResult{}, err
	}
	body, err := json.Marshal(guest.ExecRequest{Command: req.Command, Stdin: req.Stdin, Timeout: req.Timeout})
	if err != nil {
		return v1alpha1.ExecResult{}, err
	}
	res, err := proc.guest.call(ctx, http.MethodPost, "/exec", nil, bytes.NewReader(body))
	if err != nil {
		return v1alpha1.ExecResult{}, fmt.Errorf("exec in %s: %w", name, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return v1alpha1.ExecResult{}, failure(res, "exec in "+string(name))
	}
	var out guest.ExecResult
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return v1alpha1.ExecResult{}, fmt.Errorf("exec in %s: %w", name, err)
	}
	if out.TimedOut {
		return v1alpha1.ExecResult{}, fmt.Errorf("exec in %s: %q outlived its timeout of %s", name, req.Command[0], req.Timeout)
	}

	return v1alpha1.ExecResult{ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}, nil
}

// ReadFile returns the file at path, read by the helper (FILE-1, FILE-2).
func (p *Provider) ReadFile(ctx context.Context, name v1alpha1.Name, path string) ([]byte, error) {
	if err := v1alpha1.CheckPath(path); err != nil {
		return nil, err
	}
	_, proc, err := p.running(name)
	if err != nil {
		return nil, err
	}
	content, err := proc.guest.readFile(ctx, path)
	if err != nil && !errors.Is(err, v1alpha1.ErrFileNotFound) {
		return nil, fmt.Errorf("read %s in %s: %w", path, name, err)
	}

	return content, err
}

// readFile is the file at path, ErrFileNotFound where there is none.
func (c *guestClient) readFile(ctx context.Context, path string) ([]byte, error) {
	res, err := c.call(ctx, http.MethodGet, "/file", url.Values{"path": {path}}, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return io.ReadAll(res.Body)
	case guest.StatusFileNotFound:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileNotFound, path)
	}

	return nil, failure(res, "read "+path)
}

// ReadFileBounded returns the file at path, read by the helper through no link and at most limit
// bytes of it (READ-1).
func (p *Provider) ReadFileBounded(ctx context.Context, name v1alpha1.Name, path string, limit int64) ([]byte, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("%w: a read's limit is above zero", v1alpha1.ErrInvalid)
	}
	if err := v1alpha1.CheckPath(path); err != nil {
		return nil, err
	}
	_, proc, err := p.running(name)
	if err != nil {
		return nil, err
	}
	res, err := proc.guest.call(ctx, http.MethodGet, "/file", url.Values{"path": {path}, "limit": {strconv.FormatInt(limit, 10)}}, nil)
	if err != nil {
		return nil, fmt.Errorf("read %s in %s: %w", path, name, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return io.ReadAll(res.Body)
	case guest.StatusFileNotFound:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileNotFound, path)
	case guest.StatusLink:
		return nil, fmt.Errorf("%w: %s passes through a link", v1alpha1.ErrInvalid, path)
	case guest.StatusTooLarge:
		return nil, fmt.Errorf("%w: %s is past %d bytes", v1alpha1.ErrFileTooLarge, path, limit)
	case guest.StatusUnsupported:
		return nil, fmt.Errorf("%w: the kernel cannot read %s without following a link", v1alpha1.ErrUnsupported, path)
	}

	return nil, failure(res, "read "+path)
}

// WriteFile replaces the file at path with content, written by the helper, which follows no link
// (FILE-1, FILE-3, FILE-4).
func (p *Provider) WriteFile(ctx context.Context, name v1alpha1.Name, path string, content []byte) error {
	if err := v1alpha1.CheckPath(path); err != nil {
		return err
	}
	_, proc, err := p.running(name)
	if err != nil {
		return err
	}
	res, err := proc.guest.call(ctx, http.MethodPut, "/file", url.Values{"path": {path}}, bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("write %s in %s: %w", path, name, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil
	case guest.StatusLink:
		return fmt.Errorf("%w: %s passes through a link", v1alpha1.ErrInvalid, path)
	case guest.StatusUnsupported:
		return fmt.Errorf("%w: the kernel cannot write %s without following a link", v1alpha1.ErrUnsupported, path)
	}

	return failure(res, "write "+path)
}

// Dial opens a connection to one of the spec's ports on the workspace's loopback, through the
// helper (DIAL-1).
func (p *Provider) Dial(ctx context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	spec, proc, err := p.running(name)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(spec.Ports, port) {
		return nil, fmt.Errorf("%w: port %d is not the workspace's", v1alpha1.ErrInvalid, port)
	}
	conn, err := proc.guest.dial(ctx, port)
	if err != nil {
		return nil, fmt.Errorf("dial %s:%d: %w", name, port, err)
	}

	return conn, nil
}

// dial opens a connection to a port of the workspace's loopback.
func (c *guestClient) dial(ctx context.Context, port uint16) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.socket)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	req, err := http.NewRequest(http.MethodPost, "http://guest/dial?port="+strconv.Itoa(int(port)), nil)
	if err == nil {
		err = req.Write(conn)
	}
	var res *http.Response
	reader := bufio.NewReader(conn)
	if err == nil {
		res, err = http.ReadResponse(reader, req)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		err := failure(res, "the port")
		res.Body.Close()
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})

	return &bufferedConn{Conn: conn, reader: reader}, nil
}

// work is what the workspace's adapter does for its Bot. One that was given no token has done nothing yet.
func (c *guestClient) work(ctx context.Context) botsession.Work {
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()
	dial, token, err := c.adapter(ctx)
	switch {
	case errors.Is(err, v1alpha1.ErrFileNotFound):
		return botsession.None
	case err != nil:
		return botsession.Working
	}

	return botsession.Of(ctx, dial, token)
}

// taskEnd is the end of the last task the workspace's adapter ran for its Bot, none where that has none. A task
// that runs is stopped: the workspace ends next.
func (c *guestClient) taskEnd(ctx context.Context) ([]agent.Event, error) {
	dial, token, err := c.adapter(ctx)
	if errors.Is(err, v1alpha1.ErrFileNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return botsession.LastEnd(ctx, dial, token)
}

// adapter is how the workspace's adapter is reached, and the token it takes. It answers
// v1alpha1.ErrFileNotFound where that was given none.
func (c *guestClient) adapter(ctx context.Context) (botsession.Dial, string, error) {
	token, err := c.readFile(ctx, agent.TokenPath)

	return func(ctx context.Context) (net.Conn, error) { return c.dial(ctx, agent.Port) }, string(bytes.TrimSpace(token)), err
}

// bufferedConn reads first what the response's reader holds past the response.
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

// CloseWrite ends the connection's write side, so the port's listener reads EOF.
func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}

	return errors.ErrUnsupported
}
