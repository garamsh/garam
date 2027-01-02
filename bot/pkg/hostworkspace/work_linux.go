package hostworkspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const (
	gitFolder = workFolder + "/.git"
	// gitItself is what the repository's commondir says: its configuration is its own.
	gitItself = ".\n"
	gitConfig = "[core]\n\trepositoryformatversion = 0\n\tfilemode = true\n\tbare = false\n\tlogallrefupdates = true\n"
	// gitTimeout bounds the read of a configuration.
	gitTimeout = 10 * time.Second
	maxConfig  = 1 << 20
)

// readyWork makes the Bot's repository before the sandbox starts, so that the entries of WorkConfig that
// are git's are there to be bound read-only from the first run on (bot ADR 0099 decision 3). What a Bot
// wrote there in a run without them, as one of a Bot whose isolation is off is, is not taken over: the provider keeps the
// settings that say where the repository's remotes are and who commits, and moves what was there beside the
// repository, for the Bot to read. It is called while nothing of the workspace runs.
func (p *Provider) readyWork(name v1alpha1.Name, spec v1alpha1.Spec, l layout) error {
	marker := filepath.Join(p.cfg.dir(name), workReadyFile)
	if p.unsandboxed(spec) {
		// Nothing is read-only in this run.
		if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if spec.Labels[LabelBotName] == "" {
		return nil
	}
	// No sharer starts between the look for one and the marker's writing.
	home := p.homes.of(string(name))
	home.Lock()
	defer home.Unlock()

	return p.makeWork(name, l)
}

// readyHome readies the repository of home before a sharer of it starts in a
// sandbox, where no run of the home's kept its configuration and none goes on:
// the sharer would otherwise write what the home's next run takes as the
// provider's.
func (p *Provider) readyHome(home v1alpha1.Name) error {
	lock := p.homes.of(string(home))
	lock.Lock()
	defer lock.Unlock()
	if err := p.homeThere(home); err != nil {
		return err
	}
	_, err := os.Lstat(filepath.Join(p.cfg.dir(home), workReadyFile))
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if runs, err := p.runsIn(home); err != nil || runs {
		return err
	}
	p.mu.Lock()
	rec, err := p.cfg.load(home)
	p.mu.Unlock()
	if err != nil || rec.Spec.Labels[LabelBotName] == "" {
		return err
	}
	l := p.layout(home, false)
	if err := os.MkdirAll(l.data, 0o700); err != nil {
		return err
	}

	return p.makeWork(home, l)
}

// makeWork is readyWork for a run in a sandbox. The caller holds name's lock
// of p.homes.
func (p *Provider) makeWork(name v1alpha1.Name, l layout) error {
	marker := filepath.Join(p.cfg.dir(name), workReadyFile)
	// The root follows no link out of the workspace's data, whatever the Bot left there.
	root, err := os.OpenRoot(l.data)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	_, err = os.Lstat(marker)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ready := err == nil
	// A sharer with no sandbox that still runs writes what this run keeps.
	sharers, err := p.sharers(name)
	if err != nil {
		return err
	}
	open := slices.ContainsFunc(sharers, p.unsandboxed)
	if err := (work{root: root, ready: ready}).make(); err != nil {
		return fmt.Errorf("hostworkspace: make the Bot's repository ready: %w", err)
	}

	if open {
		return nil
	}
	// A run that began while the configuration was not yet the provider's may
	// still write the new one, which it was shown no read-only mount of.
	if !ready {
		if runs, err := p.runsIn(name); err != nil || runs {
			return err
		}
	}

	return os.WriteFile(marker, nil, 0o600)
}

// work is the Bot's repository as readyWork makes it.
type work struct {
	root *os.Root
	// ready says that every run since the last one kept the configuration read-only.
	ready bool
}

func (w work) make() error {
	if err := w.folder(workFolder); err != nil {
		return err
	}
	if err := w.folder(gitFolder); err != nil {
		return err
	}
	if err := w.commondir(); err != nil {
		return err
	}
	if _, err := w.root.Lstat(gitFolder + "/HEAD"); errors.Is(err, fs.ErrNotExist) {
		for _, dir := range []string{"objects/info", "objects/pack", "refs/heads", "refs/tags", "info"} {
			if err := w.root.MkdirAll(gitFolder+"/"+dir, 0o755); err != nil {
				return err
			}
		}
		if err := w.write(gitFolder+"/HEAD", "ref: refs/heads/main\n"); err != nil {
			return err
		}
	}
	if err := w.config(); err != nil {
		return err
	}

	return w.hooks()
}

// commondir leaves a repository of its own. One that is a part of another is moved aside whole: what it
// names is not the Bot's to say.
func (w work) commondir() error {
	name := gitFolder + "/commondir"
	raw, err := w.read(name)
	itself := err == nil && string(raw) == gitItself
	switch {
	case itself && w.ready:
		return nil
	case itself:
		// The file is a new one: the Bot may hold the old one by another name.
		err = w.root.Remove(name)
	case errors.Is(err, fs.ErrNotExist):
		err = nil
	default:
		if err = w.aside(gitFolder); err == nil {
			err = w.root.Mkdir(gitFolder, 0o755)
		}
	}
	if err != nil {
		return err
	}

	return w.write(name, gitItself)
}

// folder makes name a folder, and moves anything else there aside.
func (w work) folder(name string) error {
	info, err := w.root.Lstat(name)
	if err == nil && info.IsDir() {
		return nil
	}
	if err == nil {
		err = w.aside(name)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return w.root.Mkdir(name, 0o755)
}

// config leaves a configuration the Bot had no hand in.
func (w work) config() error {
	name := gitFolder + "/config"
	info, err := w.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return w.write(name, gitConfig)
	}
	if err != nil || w.ready && info.Mode().IsRegular() {
		return err
	}
	kept := ""
	if raw, err := w.read(name); err == nil {
		kept = keptConfig(raw)
	}
	if err := w.aside(name); err != nil {
		return err
	}

	return w.write(name, gitConfig+kept)
}

// hooks leaves a folder of hooks the Bot wrote none in. git's own samples do not run.
func (w work) hooks() error {
	name := gitFolder + "/hooks"
	if err := w.folder(name); err != nil || w.ready {
		return err
	}
	entries, err := fs.ReadDir(w.root.FS(), name)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sample") {
			if err := w.aside(name); err != nil {
				return err
			}

			return w.root.Mkdir(name, 0o755)
		}
	}

	return nil
}

// aside moves name to a name of its own beside the repository.
func (w work) aside(name string) error {
	base := workFolder
	if name != workFolder {
		base += "-git"
	}
	if name != workFolder && name != gitFolder {
		base += "-" + path.Base(name)
	}
	for i := 1; ; i++ {
		to := fmt.Sprintf("%s.before-%d", base, i)
		_, err := w.root.Lstat(to)
		if errors.Is(err, fs.ErrNotExist) {
			return w.root.Rename(name, to)
		}
		if err != nil {
			return err
		}
	}
}

// read is the content of a regular file, which it opens as no link and waits on as no pipe.
func (w work) read(name string) ([]byte, error) {
	info, err := w.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfig {
		return nil, fmt.Errorf("%s is no small file", name)
	}

	return w.root.ReadFile(name)
}

func (w work) write(name, content string) error {
	return w.root.WriteFile(name, []byte(content), 0o644)
}

// The settings keptConfig keeps, each with what its value may be: where remotes are, which branch follows
// which, who commits, and how the objects are written. None names a program or another file. Those of a
// partial clone are left out: they have git connect to an address by itself, on a read of the repository.
var keptSettings = []struct{ key, value *regexp.Regexp }{
	{regexp.MustCompile(`^remote\.[A-Za-z0-9._/-]+\.url$`), regexp.MustCompile(`^((https?|ssh|git)://|[A-Za-z0-9][A-Za-z0-9._-]*@)[A-Za-z0-9\[][^\s"\\]*$`)},
	{regexp.MustCompile(`^remote\.[A-Za-z0-9._/-]+\.fetch$`), regexp.MustCompile(`^\+?refs/[^\s"\\]+$`)},
	{regexp.MustCompile(`^branch\.[A-Za-z0-9._/-]+\.remote$`), regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)},
	{regexp.MustCompile(`^branch\.[A-Za-z0-9._/-]+\.merge$`), regexp.MustCompile(`^refs/[^\s"\\]+$`)},
	{regexp.MustCompile(`^user\.(name|email)$`), regexp.MustCompile(`^[^\x00-\x1f"\\]+$`)},
	{regexp.MustCompile(`^core\.repositoryformatversion$`), regexp.MustCompile(`^[01]$`)},
	{regexp.MustCompile(`^extensions\.(objectformat|refstorage)$`), regexp.MustCompile(`^[a-z0-9]+$`)},
}

// keptConfig is what of the configuration raw is kept, empty where git cannot read it.
func keptConfig(raw []byte) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	// It reads its input alone: no other configuration, no repository, and nothing the input includes.
	cmd := exec.CommandContext(ctx, "git", "config", "--file", "-", "--no-includes", "--null", "--list")
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + workspacePath, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	var kept strings.Builder
	for setting := range strings.SplitSeq(string(out), "\x00") {
		key, value, _ := strings.Cut(setting, "\n")
		for _, k := range keptSettings {
			if !k.key.MatchString(key) || !k.value.MatchString(value) {
				continue
			}
			section, name := key[:strings.IndexByte(key, '.')], key[strings.LastIndexByte(key, '.')+1:]
			if within := strings.TrimPrefix(strings.TrimSuffix(key, "."+name), section); within != "" {
				section += ` "` + within[1:] + `"`
			}
			fmt.Fprintf(&kept, "[%s]\n\t%s = \"%s\"\n", section, name, value)
		}
	}

	return kept.String()
}
