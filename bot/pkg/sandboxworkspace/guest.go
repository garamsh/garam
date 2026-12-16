package sandboxworkspace

import (
	"context"
	"fmt"
	"net"
	"slices"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/podguest"
)

// running returns the workspace's spec and its Pod's name when it runs, ErrNotRunning when it does
// not.
func (p *Provider) running(ctx context.Context, name v1alpha1.Name) (v1alpha1.Spec, string, error) {
	sandbox, spec, err := p.record(ctx, name)
	if err != nil {
		return v1alpha1.Spec{}, "", err
	}
	if phase := statusOf(sandbox).Phase; phase != v1alpha1.PhaseRunning {
		return v1alpha1.Spec{}, "", fmt.Errorf("%w: %s is %s", v1alpha1.ErrNotRunning, name, phase)
	}

	return spec, podOf(sandbox), nil
}

// Exec runs one command in the workspace through its Pod's exec, which mvmd's shim carries into the
// VM (EXEC-1, mvmd ADR 0118 item 4). A command that outlives req.Timeout is an error, not a result.
func (p *Provider) Exec(ctx context.Context, name v1alpha1.Name, req v1alpha1.ExecRequest) (v1alpha1.ExecResult, error) {
	if len(req.Command) == 0 {
		return v1alpha1.ExecResult{}, fmt.Errorf("%w: no command", v1alpha1.ErrInvalid)
	}
	_, pod, err := p.running(ctx, name)
	if err != nil {
		return v1alpha1.ExecResult{}, err
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	return p.guest.Exec(ctx, pod, req.Command, req.Stdin)
}

// ReadFile returns the file at path, read by the helper (FILE-1, FILE-2).
func (p *Provider) ReadFile(ctx context.Context, name v1alpha1.Name, path string) ([]byte, error) {
	if err := v1alpha1.CheckPath(path); err != nil {
		return nil, err
	}
	_, pod, err := p.running(ctx, name)
	if err != nil {
		return nil, err
	}

	return podguest.ReadFile(ctx, p.guest, pod, path)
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
	_, pod, err := p.running(ctx, name)
	if err != nil {
		return nil, err
	}

	return podguest.ReadFileBounded(ctx, p.guest, pod, path, limit)
}

// WriteFile replaces the file at path with content, written by the helper, which follows no link
// (FILE-1, FILE-3).
func (p *Provider) WriteFile(ctx context.Context, name v1alpha1.Name, path string, content []byte) error {
	if err := v1alpha1.CheckPath(path); err != nil {
		return err
	}
	_, pod, err := p.running(ctx, name)
	if err != nil {
		return err
	}

	return podguest.WriteFile(ctx, p.guest, pod, path, content)
}

// Dial opens a connection to one of the spec's ports through the Pod's port-forward (DIAL-1).
func (p *Provider) Dial(ctx context.Context, name v1alpha1.Name, port uint16) (net.Conn, error) {
	spec, pod, err := p.running(ctx, name)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(spec.Ports, port) {
		return nil, fmt.Errorf("%w: port %d is not one of the spec's", v1alpha1.ErrInvalid, port)
	}

	return p.guest.Dial(ctx, pod, port)
}
