package hostworkspace

import (
	"context"
	"errors"
	"os"
	"path"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// openCode is opencode in a sandbox of its own on one store of the workspace:
// the workspace's files, no network, no login, and a configuration of its own,
// so that nothing the Bot configured runs in it.
func (p *Provider) openCode(ctx context.Context, l layout, store openCodeStore) (openCode, error) {
	const xdg = "/tmp/xdg"
	data := xdg + "/data"
	s := sandboxSpec{
		hostname: "forget",
		home:     "/tmp",
		folders:  []string{"--tmpfs", "/tmp", "--tmpfs", "/run"},
		workdir:  "/tmp",
		stage:    []string{"run", "--workdir", "/tmp"},
		writable: []string{"/tmp", v1alpha1.DataPath},
	}
	for _, at := range p.cfg.ReadOnly {
		s.binds = append(s.binds, "--ro-bind", at, at)
	}
	if store.login {
		s.binds = append(s.binds, "--bind", store.host(), data+"/opencode")
		s.writable = []string{"/tmp"}
	} else {
		// The whole folder is bound, so that a link in it resolves as it does in
		// the workspace and names nothing of the host's.
		s.binds = append(s.binds, "--bind", l.data, v1alpha1.DataPath)
		data = path.Join(v1alpha1.DataPath, path.Dir(store.under))
	}
	s.env = []map[string]string{p.cfg.Env, {
		"XDG_DATA_HOME": data, "XDG_CONFIG_HOME": xdg + "/config",
		"XDG_STATE_HOME": xdg + "/state", "XDG_CACHE_HOME": xdg + "/cache",
		"OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1",
	}}
	program := []string{openCodeHarness}
	if e, ok := p.cfg.Engines[openCodeHarness]; ok && len(e.Command) > 0 {
		program = e.Command
	}
	run := func(ctx context.Context, argv []string) (int, []byte, error) {
		ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
		defer cancel()
		sandbox := s
		sandbox.argv = argv
		var out limited
		code, err := p.bubblewrap.once(ctx, sandbox, streams{out: &out, err: &out})
		if out.over {
			return 0, nil, errors.New("a command printed more than is read")
		}

		return code, out.buf.Bytes(), err
	}
	if _, err := os.Stat(store.host()); err != nil {
		return openCode{}, err
	}

	return openCode{store: store, run: run, program: program, database: path.Join(data, "opencode", openCodeDatabase)}, nil
}
