package hostworkspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/trash"
)

func TestKeep(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	outside := filepath.Join(root, "outside")
	write := func(at string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(at), 0o700))
		require.NoError(t, os.WriteFile(at, []byte("x"), 0o600))
	}
	kept := []string{
		"data/memory/topic.md", "data/repo/made.go", "data/repo/.env.example", "data/repo/auth.json",
		"engine/projects/-data/memory/MEMORY.md", "engine/settings.json",
		// A sharer's own, beside its record (SHARE-1).
		"claude/projects/-data/memory/MEMORY.md", "claude-adapter/sessions.json",
	}
	records := []string{
		"engine/projects/-data/one.jsonl", "engine/history.jsonl", "home/.codex/sessions/2026/r.jsonl",
		"claude/projects/-data/one.jsonl", "claude/history.jsonl",
	}
	secrets := []string{
		"engine/.credentials.json", "engine/auth.json", "data/.mcp.json", "data/repo/.env", "home/.ssh/id_ed25519",
		"home/.docker/config.json", "home/.local/share/opencode/auth.json", "data/closed/.netrc",
	}
	for _, at := range append(append(append([]string{}, kept...), records...), secrets...) {
		write(filepath.Join(dir, at))
	}
	write(filepath.Join(dir, "scratch/tmp/file"))
	write(filepath.Join(outside, ".env"))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "data/link")))
	require.NoError(t, os.Chmod(filepath.Join(dir, "data/closed"), 0o000))

	require.NoError(t, keep(dir, "helper", true))

	trashed := filepath.Join(data, "Trash/files/bot-helper")
	for _, at := range kept {
		assert.FileExists(t, filepath.Join(trashed, at), at)
	}
	for _, at := range append(secrets, records...) {
		assert.NoFileExists(t, filepath.Join(trashed, at), at)
		assert.NoFileExists(t, filepath.Join(dir, at), at)
	}
	assert.NoDirExists(t, filepath.Join(trashed, "scratch"))
	assert.FileExists(t, filepath.Join(outside, ".env"), "what a link points at stays")
}

func TestKeep_LeavesTheRecordsUnlessTheChatGoesToo(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	record := filepath.Join(dir, "engine/history.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(record), 0o700))
	require.NoError(t, os.WriteFile(record, nil, 0o600))

	require.NoError(t, keep(dir, "helper", false))

	assert.FileExists(t, filepath.Join(data, "Trash/files/bot-helper/engine/history.jsonl"))
}

func TestKeep_WithNoTrashChangesNothing(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "xdg")
	require.NoError(t, os.MkdirAll(data, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(data, "Trash"), nil, 0o600))
	t.Setenv("XDG_DATA_HOME", data)
	dir := filepath.Join(root, "workspace")
	secret := filepath.Join(dir, "data/.env")
	require.NoError(t, os.MkdirAll(filepath.Dir(secret), 0o700))
	require.NoError(t, os.WriteFile(secret, nil, 0o600))

	require.Error(t, keep(dir, "helper", true))

	assert.FileExists(t, secret)
}

// aFolder is a workspace's folder below a trash of the test's own, and writes into it.
func aFolder(t *testing.T) (dir, trashed string, write func(at, content string)) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "xdg"))
	dir = filepath.Join(root, "workspace")
	write = func(at, content string) {
		t.Helper()
		at = filepath.Join(dir, at)
		require.NoError(t, os.MkdirAll(filepath.Dir(at), 0o700))
		require.NoError(t, os.WriteFile(at, []byte(content), 0o600))
	}

	return dir, filepath.Join(root, "xdg/Trash/files/bot-helper"), write
}

// TestKeep_OpensNoLoginFileItRemoves holds that a login file is removed by its name alone. A file
// that cannot be read would fail an open, its mode, seen through a second name, would show one that
// made it readable first, and a link is removed while what it points at stays.
func TestKeep_OpensNoLoginFileItRemoves(t *testing.T) {
	dir, trashed, write := aFolder(t)
	outside := filepath.Join(t.TempDir(), "outside")
	require.NoError(t, os.Mkdir(outside, 0o700))
	for _, name := range []string{".credentials.json", ".claude.json"} {
		write("engine/"+name, "x")
		require.NoError(t, os.Chmod(filepath.Join(dir, "engine", name), 0))
		require.NoError(t, os.Link(filepath.Join(dir, "engine", name), filepath.Join(outside, name)))
		target := filepath.Join(outside, "linked"+name)
		require.NoError(t, os.WriteFile(target, []byte("x"), 0o000))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "home"), 0o700))
		require.NoError(t, os.Symlink(target, filepath.Join(dir, "home", name)))
	}

	require.NoError(t, keep(dir, "helper", false))

	for _, name := range []string{".credentials.json", ".claude.json"} {
		for _, at := range []string{"engine/" + name, "home/" + name} {
			_, err := os.Lstat(filepath.Join(trashed, at))
			assert.ErrorIs(t, err, os.ErrNotExist, at)
		}
		for _, at := range []string{name, "linked" + name} {
			info, err := os.Stat(filepath.Join(outside, at))
			require.NoError(t, err)
			assert.Zero(t, info.Mode().Perm(), at)
		}
	}
}

func TestKeep_TellsASecretByWhatItHolds(t *testing.T) {
	dir, trashed, write := aFolder(t)
	const key = "-----BEGIN OPENSSH PRIVATE KEY-----\nx\n"
	secrets := map[string]string{
		"home/.pypirc": "x", "home/.pgpass": "x", "home/.config/gcloud/credentials.db": "x", "home/.azure/token": "x",
		"home/.cargo/credentials.toml": "x", "home/.cargo/credentials": "x", "data/server.pem": key, "home/keys/id_work": key,
		"data/.npmrc": "registry=https://r\n//r/:_authToken=abc\n", "data/old/.npmrc": "_password = abc\n",
		"engine/opencode.db": "x", "home/.local/share/opencode/opencode-dev.db-wal": "x",
		"home/.config/git/credentials": "x",
	}
	kept := map[string]string{
		"data/cert.pem": "-----BEGIN CERTIFICATE-----\n", "home/keys/id_work.pub": "ssh-ed25519 x",
		"home/.npmrc": "registry=https://r\n# _authToken=\n", "data/.env.sample": "x", "data/.env.template": "x",
		"data/opencode.db": "a file the Bot made",
	}
	for at, content := range secrets {
		write(at, content)
	}
	for at, content := range kept {
		write(at, content)
	}

	require.NoError(t, keep(dir, "helper", false))

	for at := range secrets {
		assert.NoFileExists(t, filepath.Join(trashed, at), at)
	}
	for at := range kept {
		assert.FileExists(t, filepath.Join(trashed, at), at)
	}
}

func TestKeep_TakesWhatSignsInOutOfARepositorysAddresses(t *testing.T) {
	dir, trashed, write := aFolder(t)
	const config = "[core]\n\tbare = false\n" +
		"[remote \"origin\"]\n\turl = https://ann:tok1@example.com/a.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n" +
		"\tpushurl = \"HTTPS://tok2@example.com/a.git\"\n" +
		"[url \"https://tok3@example.com/\"]\n\tinsteadOf = https://example.com/\n" +
		"[remote \"mirror\"]\r\n\turl = ssh://git:tok4@example.com/a.git\r\n" +
		"[remote \"plain\"]\n\turl = ssh://git@example.com/a.git\n\tpushurl = git@example.com:a.git\n" +
		"[user]\n\temail = ann@example.com\n"
	const signedOut = "[core]\n\tbare = false\n" +
		"[remote \"origin\"]\n\turl = https://example.com/a.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n" +
		"\tpushurl = \"HTTPS://example.com/a.git\"\n" +
		"[url \"https://example.com/\"]\n\tinsteadOf = https://example.com/\n" +
		"[remote \"mirror\"]\r\n\turl = ssh://example.com/a.git\r\n" +
		"[remote \"plain\"]\n\turl = ssh://git@example.com/a.git\n\tpushurl = git@example.com:a.git\n" +
		"[user]\n\temail = ann@example.com\n"
	write("data/repo/.git/config", config)
	write("home/closed/.git/config", config)
	require.NoError(t, os.Chmod(filepath.Join(dir, "home/closed/.git/config"), 0))
	// Neither another name of the file nor what a link names is the workspace's to change.
	outside := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(outside, []byte(config), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "data/linked/.git"), 0o700))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "data/linked/.git/config")))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "data/named/.git"), 0o700))
	require.NoError(t, os.Link(outside, filepath.Join(dir, "data/named/.git/config")))

	require.NoError(t, keep(dir, "helper", false))

	for _, at := range []string{"data/repo/.git/config", "data/named/.git/config"} {
		got, err := os.ReadFile(filepath.Join(trashed, at))
		require.NoError(t, err)
		assert.Equal(t, signedOut, string(got), at)
	}
	closed := filepath.Join(trashed, "home/closed/.git/config")
	require.NoError(t, os.Chmod(closed, 0o600))
	got, err := os.ReadFile(closed)
	require.NoError(t, err)
	assert.Equal(t, signedOut, string(got))
	left, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, config, string(left))
}

func TestKeep_RemovesEveryRecordWithTheChat(t *testing.T) {
	dir, trashed, write := aFolder(t)
	records := []string{
		"home/.codex/archived_sessions/a.jsonl", "home/.codex/session_index.jsonl", "engine/plans/one.md",
		"engine/paste-cache/one.txt", "engine/transcripts/one.jsonl",
	}
	for _, at := range records {
		write(at, "x")
	}
	write("data/kept", "x")

	require.NoError(t, keep(dir, "helper", true))

	for _, at := range records {
		assert.NoFileExists(t, filepath.Join(trashed, at), at)
	}
}

// A name that is not UTF-8, as an archive made with another code page unpacks.
func TestKeep_TakesNamesThatAreNotUTF8(t *testing.T) {
	dir, trashed, write := aFolder(t)
	const name = "\xc7\xd1\xb1\xdb"
	write("data/"+name+"/"+name, "x")
	write("data/"+name+"/.env", "x")
	write("engine/projects/"+name+"/"+name+".jsonl", "x")

	require.NoError(t, keep(dir, "helper", true))

	assert.FileExists(t, filepath.Join(trashed, "data", name, name))
	assert.NoFileExists(t, filepath.Join(trashed, "data", name, ".env"))
	assert.NoFileExists(t, filepath.Join(trashed, "engine/projects", name, name+".jsonl"))
}

func TestKeep_ARefusedRenameRemovesNothing(t *testing.T) {
	dir, trashed, write := aFolder(t)
	write("data/made", "x")
	write("data/.env", "x")
	require.NoError(t, trash.Available(filepath.Join(dir, "x")))
	files := filepath.Dir(trashed)
	require.NoError(t, os.Chmod(files, 0o500))
	t.Cleanup(func() { _ = os.Chmod(files, 0o700) })

	require.ErrorIs(t, keep(dir, "helper", true), trash.ErrUnavailable)

	assert.FileExists(t, filepath.Join(dir, "data/made"))
	assert.FileExists(t, filepath.Join(dir, "data/.env"))
}

func TestKeep_AFailedMoveIsTakenBack(t *testing.T) {
	dir, trashed, write := aFolder(t)
	write("data/made", "x")
	write("home/made", "x")
	moveToTrash = func(string, time.Time) error { return errors.New("the disk failed") }
	t.Cleanup(func() { moveToTrash = trash.Move })

	require.Error(t, keep(dir, "helper", false))

	assert.FileExists(t, filepath.Join(dir, "data/made"))
	assert.FileExists(t, filepath.Join(dir, "home/made"))
	assert.NoDirExists(t, filepath.Join(dir, "bot-helper"))
	moveToTrash = trash.Move
	require.NoError(t, keep(dir, "helper", false))
	assert.FileExists(t, filepath.Join(trashed, "data/made"))
}

// A removal that ended with the daemon, at each step, is done again.
func TestKeep_GoesOnAfterEachStep(t *testing.T) {
	for step, left := range map[string][]string{
		"the folder was made":           {"data/made", "home/made"},
		"one part was staged":           {"bot-helper/data/made", "home/made"},
		"every part was staged":         {"bot-helper/data/made", "bot-helper/home/made"},
		"the parts were being stripped": {"bot-helper/data/made", "bot-helper/home/made", "bot-helper/home/.netrc"},
	} {
		t.Run(step, func(t *testing.T) {
			dir, trashed, write := aFolder(t)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "bot-helper"), 0o700))
			for _, at := range left {
				write(at, "x")
			}

			require.NoError(t, keep(dir, "helper", false))

			assert.FileExists(t, filepath.Join(trashed, "data/made"))
			assert.FileExists(t, filepath.Join(trashed, "home/made"))
			assert.NoFileExists(t, filepath.Join(trashed, "home/.netrc"))
			// The move done, only the record is left to remove.
			require.NoError(t, keep(dir, "helper", false))
			assert.NoDirExists(t, trashed+".2")
		})
	}
}

func TestRun_TakesBackAMoveCutShortBeforeTheWorkspaceStarts(t *testing.T) {
	p := &Provider{cfg: Config{Place: "place", StateDir: t.TempDir()}}
	const name = v1alpha1.Name("ws")
	dir := p.cfg.dir(name)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "bot-helper/data"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bot-helper/data/made"), nil, 0o600))
	require.NoError(t, p.cfg.save(name, record{Spec: v1alpha1.Spec{Labels: map[string]string{LabelBotName: "helper"}}}))

	require.NoError(t, p.run(name, false))

	assert.FileExists(t, filepath.Join(dir, "data/made"))
	assert.NoDirExists(t, filepath.Join(dir, "bot-helper"))
}
