package hostworkspace

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"syscall"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// openCode is opencode in a sandbox of its own on one store of the workspace:
// the workspace's files, no network, no login, and a configuration of its own,
// so that nothing the Bot configured runs in it.
func (p *Provider) openCode(ctx context.Context, l layout, store openCodeStore, temporary string) (openCode, error) {
	if err := roomToRewrite(store, temporary); err != nil {
		return openCode{}, err
	}
	const xdg, sqliteTmp = "/tmp/xdg", "/run/sqlite"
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
	s.binds = append(s.binds, "--bind", temporary, sqliteTmp)
	s.writable = append(s.writable, sqliteTmp)
	s.env = []map[string]string{p.cfg.Env, {
		"SQLITE_TMPDIR": sqliteTmp,
		"XDG_DATA_HOME": data, "XDG_CONFIG_HOME": xdg + "/config",
		"XDG_STATE_HOME": xdg + "/state", "XDG_CACHE_HOME": xdg + "/cache",
		"OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1",
	}}
	program := []string{openCodeHarness}
	if e, ok := p.cfg.Engines[openCodeHarness]; ok && len(e.Command) > 0 {
		program = e.Command
	} else {
		p.giveOpencode(&s)
	}
	fetched, err := p.fetchedMount(&s, openCodeHarness)
	if err != nil {
		return openCode{}, err
	}
	if file := fetched[openCodeHarness]; file != "" {
		program = []string{file}
	}
	run := func(ctx context.Context, argv []string, out io.Writer) (int, []byte, error) {
		ctx, cancel := context.WithTimeout(ctx, forgetTimeout)
		defer cancel()
		sandbox := s
		sandbox.argv = argv
		var reported limited
		code, err := p.bubblewrap.once(ctx, sandbox, streams{out: out, err: &reported})

		return code, reported.buf.Bytes(), err
	}

	return openCode{store: store, run: run, program: program, database: path.Join(data, "opencode", openCodeDatabase)}, nil
}

// roomToRewrite reports an error where a disk has no room for the copy of the
// database that rewriting it makes, so that nothing is removed which could not
// be cleared.
func roomToRewrite(store openCodeStore, temporary string) error {
	var size int64
	for _, name := range []string{openCodeDatabase, openCodeDatabase + "-wal"} {
		info, err := os.Lstat(filepath.Join(store.host(), name))
		switch {
		case err == nil:
			size += info.Size()
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
	}
	for _, at := range []string{store.host(), temporary} {
		var disk syscall.Statfs_t
		if err := syscall.Statfs(at, &disk); err != nil {
			return err
		}
		if int64(disk.Bavail)*disk.Bsize < 2*size { //nolint:gosec,unconvert // blocks of a real disk
			return errors.New("the disk has no room to rewrite opencode's database")
		}
	}

	return nil
}
