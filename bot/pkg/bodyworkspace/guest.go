package bodyworkspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// Exec runs one command in the computer (EXEC-1).
func (p *Provider) Exec(ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	return p.cfg.Computers.Exec(ctx, name, req)
}

// ReadFile reads a file of the computer, or one of the adapter's token directory (FILE-1).
func (p *Provider) ReadFile(ctx context.Context, name v1alpha1.Name, path string) ([]byte, error) {
	if !ofAdapter(path) {
		return p.cfg.Computers.ReadFile(ctx, name, path)
	}
	if err := p.adapterRuns(ctx, name, path); err != nil {
		return nil, err
	}

	return podguest.ReadFile(ctx, p.adapter, string(name), path)
}

// ReadFileBounded is ReadFile through no link and of at most limit bytes (READ-1).
func (p *Provider) ReadFileBounded(ctx context.Context, name v1alpha1.Name, path string, limit int64) ([]byte, error) {
	if !ofAdapter(path) {
		return p.cfg.Computers.ReadFileBounded(ctx, name, path, limit)
	}
	if limit <= 0 {
		return nil, fmt.Errorf("%w: a read's limit is above zero", v1alpha1.ErrInvalid)
	}
	if err := p.adapterRuns(ctx, name, path); err != nil {
		return nil, err
	}

	return podguest.ReadFileBounded(ctx, p.adapter, string(name), path, limit)
}

// WriteFile writes a file of the computer, or one of the adapter's token directory (FILE-1).
func (p *Provider) WriteFile(ctx context.Context, name v1alpha1.Name, path string, content []byte) error {
	if !ofAdapter(path) {
		return p.cfg.Computers.WriteFile(ctx, name, path, content)
	}
	if err := p.adapterRuns(ctx, name, path); err != nil {
		return err
	}

	return podguest.WriteFile(ctx, p.adapter, string(name), path, content)
}

// Dial opens a connection to one of the spec's ports, which the adapter serves (DIAL-1).
func (p *Provider) Dial(ctx context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	ws, err := p.Get(ctx, name)
	switch {
	case err != nil:
		return nil, err
	case ws.Status.Phase != v1alpha1.PhaseRunning:
		return nil, fmt.Errorf("%w: %s is %s", v1alpha1.ErrNotRunning, name, ws.Status.Phase)
	case !slices.Contains(ws.Spec.Ports, port):
		return nil, fmt.Errorf("%w: port %d is not one of the spec's", v1alpha1.ErrInvalid, port)
	}

	return p.adapter.Dial(ctx, string(name), port)
}

// ofAdapter says whether path is in the directory of tokens, which is the adapter's at a body: no engine
// of the computer reads one there.
func ofAdapter(path string) bool { return strings.HasPrefix(path, access.TokenDir) }

func (p *Provider) adapterRuns(ctx context.Context, name v1alpha1.Name, path string) error {
	if err := v1alpha1.CheckPath(path); err != nil {
		return err
	}
	ws, err := p.Get(ctx, name)
	if err != nil {
		return err
	}
	if ws.Status.Phase != v1alpha1.PhaseRunning {
		return fmt.Errorf("%w: %s is %s", v1alpha1.ErrNotRunning, name, ws.Status.Phase)
	}

	return nil
}

// clearTokens deletes from the computer what the engine before was given there, so that nothing serves or
// calls with it (bot ADR 0153 decision 4).
func (p *Provider) clearTokens(ctx context.Context, name v1alpha1.Name) error {
	dir := strings.TrimSuffix(access.TokenDir, "/")
	res, err := p.cfg.Computers.Exec(ctx, name, v1alpha1.ExecRequest{
		Command: []string{"sh", "-c", `test ! -e "$1" || find "$1" -mindepth 1 -delete`, "sh", dir},
		Timeout: time.Minute,
	})
	if err != nil {
		return fmt.Errorf("delete the tokens of the engine before: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("delete the tokens of the engine before: exit %d: %s", res.ExitCode, bytes.TrimSpace(res.Stderr))
	}

	return nil
}

// endProcesses ends in the computer what the engine before left running, as the adapter does after every
// task (bot ADR 0153 decision 12). It is also how a computer whose helper cannot do that is found before its
// body is given a first task: such a computer gets no body.
func (p *Provider) endProcesses(ctx context.Context, name v1alpha1.Name) error {
	res, err := p.cfg.Computers.Exec(ctx, name, v1alpha1.ExecRequest{
		Command: []string{podguest.HelperPath, "end"},
		Timeout: time.Minute,
	})
	if err != nil {
		return fmt.Errorf("end the processes of the computer: %w", err)
	}
	// A helper that has no such command says how it is called.
	if res.ExitCode != 0 && bytes.HasPrefix(res.Stderr, []byte("usage:")) {
		return &UnmetError{Why: "the computer's file helper is older than a body needs: the computer has to be made anew"}
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("end the processes of the computer: exit %d: %s", res.ExitCode, bytes.TrimSpace(res.Stderr))
	}

	return nil
}

// adapterGuest reaches into the adapter's container by exec alone, which is all the connector may.
type adapterGuest struct {
	rest      *rest.Config
	kube      kubernetes.Interface
	namespace string
}

var _ podguest.Guest = (*adapterGuest)(nil)

// Exec runs command in the adapter's container.
func (g *adapterGuest) Exec(ctx context.Context, pod string, command []string, stdin []byte) (v1alpha1.ExecResult, error) {
	guest := podguest.Cluster{Rest: g.rest, Kube: g.kube, Namespace: g.namespace, Container: containerAdapter}

	return guest.Exec(ctx, pod, command, stdin)
}

// Dial runs the file helper's dial in the adapter's container and is the other end of its stdin and stdout.
func (g *adapterGuest) Dial(ctx context.Context, pod string, port uint16) (net.Conn, error) {
	command := []string{podguest.HelperPath, "dial", strconv.Itoa(int(port))}
	req := g.kube.CoreV1().RESTClient().Post().Resource("pods").Namespace(g.namespace).Name(pod).SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: containerAdapter, Command: command, Stdin: true, Stdout: true, Stderr: true,
		}, scheme.ParameterCodec)
	executor, err := remotecommand.NewSPDYExecutor(g.rest, http.MethodPost, req.URL())
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", pod, err)
	}

	return relay(ctx, pod, executor.StreamWithContext)
}

// dialTimeout bounds a dial until the relay runs, whatever ctx allows.
const dialTimeout = 30 * time.Second

// relay is a connection over the stdin and stdout of one command, which stream runs. It is answered once
// the command runs, and outlives ctx.
func relay(ctx context.Context, pod string, stream func(context.Context, remotecommand.StreamOptions) error) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	running, stop := context.WithCancel(context.WithoutCancel(ctx))
	caller, bridge := net.Pipe()
	stdin := &signalled{Reader: bridge, read: make(chan struct{})}
	ended := make(chan error, 1)
	go func() {
		defer stop()
		ended <- stream(running, remotecommand.StreamOptions{Stdin: stdin, Stdout: bridge, Stderr: io.Discard})
		_ = bridge.Close()
	}()
	select {
	case <-stdin.read:
		return &relayed{Conn: caller, stop: stop}, nil
	case err := <-ended:
		_ = caller.Close()
		if err == nil {
			err = errors.New("the relay ended")
		}
		return nil, fmt.Errorf("dial %s: %w", pod, err)
	case <-ctx.Done():
		stop()
		_ = caller.Close()
		return nil, fmt.Errorf("dial %s: %w", pod, ctx.Err())
	}
}

// signalled closes read when it is first read from, which the client does once the command runs.
type signalled struct {
	io.Reader
	once sync.Once
	read chan struct{}
}

func (s *signalled) Read(b []byte) (int, error) {
	s.once.Do(func() { close(s.read) })

	return s.Reader.Read(b)
}

// relayed ends the relay's run with the connection.
type relayed struct {
	net.Conn
	stop context.CancelFunc
}

func (c *relayed) Close() error {
	err := c.Conn.Close()
	c.stop()

	return err
}

// bodyPod is the Pod of the body of name, nil where there is none.
func (p *Provider) bodyPod(ctx context.Context, name v1alpha1.Name) (*corev1.Pod, error) {
	pod, err := p.kube.CoreV1().Pods(p.cfg.Namespace).Get(ctx, string(name), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get the body of %s: %w", name, err)
	}

	return pod, nil
}
