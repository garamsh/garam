package guest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/guestfile"
)

// notFoundExit is the exit code of a command that could not be started, as a shell answers one it
// cannot find.
const notFoundExit = 127

func (g *helper) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /exec", g.exec)
	mux.HandleFunc("GET /file", readFile)
	mux.HandleFunc("PUT /file", writeFile)
	mux.HandleFunc("POST /dial", g.dial)
	mux.HandleFunc("POST /stop", g.stop)

	return mux
}

func (g *helper) exec(w http.ResponseWriter, r *http.Request) {
	var req ExecRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Command) == 0 {
		http.Error(w, "the request names no command", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	cmd := g.command(ctx, req.Command)
	if g.grouped {
		InConversation(cmd, ShellPath)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(req.Stdin), &stdout, &stderr
	result := ExecResult{}
	if err := g.start(cmd); err != nil {
		if errors.Is(err, errStopping) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		result.ExitCode = notFoundExit
		result.Stderr = []byte(err.Error() + "\n")
		writeJSON(w, result)
		return
	}
	err := cmd.Wait()
	g.untrack(cmd)
	result.ExitCode = exitCode(cmd, err)
	result.Stdout, result.Stderr = stdout.Bytes(), stderr.Bytes()
	result.TimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
	writeJSON(w, result)
}

// exitCode is the command's exit code, and 128 plus the signal for one a signal ended, its timeout's
// among them, as a shell reports it.
func exitCode(cmd *exec.Cmd, err error) int32 {
	if cmd.ProcessState == nil {
		return 1
	}
	status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		return int32(128 + status.Signal()) //nolint:gosec // a signal number is small
	}
	if err != nil && cmd.ProcessState.ExitCode() == 0 {
		return 1
	}

	return int32(cmd.ProcessState.ExitCode()) //nolint:gosec // an exit code fits
}

func readFile(w http.ResponseWriter, r *http.Request) {
	if limit := r.URL.Query().Get("limit"); limit != "" {
		readBounded(w, r.URL.Query().Get("path"), limit)
		return
	}
	f, err := os.Open(r.URL.Query().Get("path"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, err.Error(), StatusFileNotFound)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		http.Error(w, "the path holds no regular file", StatusFileNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.Copy(w, f)
}

// readBounded answers the file at path where it is at most limit bytes, and follows no link (READ-1).
func readBounded(w http.ResponseWriter, path, limit string) {
	n, err := strconv.ParseInt(limit, 10, 64)
	if err != nil || n <= 0 {
		http.Error(w, "limit is not a number above zero", http.StatusBadRequest)
		return
	}
	var content bytes.Buffer
	err = guestfile.Read(path, n, &content)
	switch {
	case err == nil:
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(content.Bytes())
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, err.Error(), StatusFileNotFound)
	case errors.Is(err, guestfile.ErrLink):
		http.Error(w, err.Error(), StatusLink)
	case errors.Is(err, guestfile.ErrTooLarge):
		http.Error(w, err.Error(), StatusTooLarge)
	case errors.Is(err, guestfile.ErrUnsupported):
		http.Error(w, err.Error(), StatusUnsupported)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeFile(w http.ResponseWriter, r *http.Request) {
	err := guestfile.Write(r.URL.Query().Get("path"), r.Body)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, guestfile.ErrLink):
		http.Error(w, err.Error(), StatusLink)
	case errors.Is(err, guestfile.ErrUnsupported):
		http.Error(w, err.Error(), StatusUnsupported)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// dial joins the provider's connection to a TCP port on the sandbox's loopback, or, where it asks for
// interface 2's port and the entrypoint serves at a socket, to that socket: it answers 200, and from then on
// the connection carries the bytes both ways.
func (g *helper) dial(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.ParseUint(r.URL.Query().Get("port"), 10, 16)
	if err != nil || port == 0 {
		http.Error(w, "port is not 1 to 65535", http.StatusBadRequest)
		return
	}
	conn, err := g.reach(uint16(port))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		conn.Close()
		http.Error(w, "the connection cannot be taken over", http.StatusInternalServerError)
		return
	}
	peer, buffered, err := hijacker.Hijack()
	if err != nil {
		conn.Close()
		return
	}
	_, _ = peer.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
	join(conn, peer, buffered.Reader)
}

// reach connects to what serves port in the sandbox. Where the port is interface 2's and there is a socket
// for it, it is that socket and never the port, which whatever shares the network could listen at.
func (g *helper) reach(port uint16) (conn net.Conn, err error) {
	if port == agent.Port && g.cfg.agentSocket != "" {
		return net.DialTimeout("unix", g.cfg.agentSocket, 10*time.Second)
	}
	for _, host := range []string{"127.0.0.1", "::1"} {
		if conn, err = net.DialTimeout("tcp", net.JoinHostPort(host, strconv.FormatUint(uint64(port), 10)), 10*time.Second); err == nil {
			break
		}
	}

	return conn, err
}

// join copies between a and b until either ends, ending the other's write side so its peer reads EOF.
func join(a, b net.Conn, bufferedB *bufio.Reader) {
	defer a.Close()
	defer b.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(a, bufferedB)
		closeWrite(a)
		close(done)
	}()
	_, _ = io.Copy(b, a)
	closeWrite(b)
	<-done
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

func (g *helper) stop(w http.ResponseWriter, r *http.Request) {
	grace, err := time.ParseDuration(r.URL.Query().Get("grace"))
	if err != nil || grace < 0 {
		grace = 0
	}
	w.WriteHeader(http.StatusAccepted)
	go g.end(grace)
}

// forward joins each connection to the sandbox's proxy port with one to the egress proxy's socket, and,
// where want is set, only once the connection has shown that credential (authorized). Of the connections
// that have not shown it yet, unshownLimit are held at most, the oldest ending for a newer one: whatever
// shares the network may connect, and the workspace's own show the credential as soon as they connect. An
// Accept that fails, as one does while the helper has no descriptor left, is tried again: only the
// listener's close ends it.
func (g *helper) forward(listener net.Listener, want string) {
	var unshown unshownConns
	var wait time.Duration
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			wait = min(max(2*wait, 5*time.Millisecond), time.Second)
			time.Sleep(wait)
			continue
		}
		wait = 0
		if want != "" {
			unshown.add(conn)
		}
		go func() {
			var sent io.Reader = conn
			if want != "" {
				var err error
				sent, err = authorized(conn, want)
				unshown.remove(conn)
				if err != nil {
					conn.Close()
					return
				}
			}
			proxy, err := net.Dial("unix", g.cfg.egress)
			if err != nil {
				conn.Close()
				return
			}
			join(proxy, conn, bufio.NewReader(sent))
		}()
	}
}

// unshownLimit is how many connections the proxy port holds that have not shown its word.
const unshownLimit = 128

// unshownConns are those connections, oldest first.
type unshownConns struct {
	mu    sync.Mutex
	conns []net.Conn
}

func (u *unshownConns) add(conn net.Conn) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.conns) == unshownLimit {
		_ = u.conns[0].Close()
		u.conns = u.conns[1:]
	}
	u.conns = append(u.conns, conn)
}

func (u *unshownConns) remove(conn net.Conn) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.conns = slices.DeleteFunc(u.conns, func(c net.Conn) bool { return c == conn })
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
