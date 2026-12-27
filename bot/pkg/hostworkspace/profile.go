package hostworkspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// HarnessLabel is the label a spec names its harness in where the harness is not claude-code. A
// spec without it is claude-code's, so a workspace made before the engines keeps its spec.
const HarnessLabel = "bot.garam.sh/harness"

// Profile is what the sandbox does differently for one engine (bot ADR 0099 decision 2): the folder
// the engine keeps its login in, the configuration in that folder the sandbox never writes or
// creates, and the hosts the engine must reach for its sign-in and model. Everything else is the
// same for every engine.
type Profile struct {
	// Login is the engine's login folder, relative to the person's home, such as ".codex". The
	// sandbox binds it read-write at the same path below the workspace's HOME, so the engine reads
	// and renews its own login there, as when the person runs it. Empty, the engine has no login
	// folder the sandbox binds: its login is elsewhere, such as the OS keyring.
	Login string
	// Config are the entries of the login folder that hold configuration a run of the engine, the
	// person's own outside the sandbox among them, would read later: each a base name or a pattern
	// of filepath.Match, a folder's with a trailing slash. The sandbox binds each read-only, and one
	// that does not exist read-only and empty, so the workspace can neither change nor create it.
	Config []string
	// OwnConfig are further entries of the same form, kept read-only over an engine folder that is a
	// workspace's own and not over the person's, where an empty entry would show in their own runs.
	OwnConfig []string
	// Cleared are the entries the engine writes itself and would read as configuration later, taken
	// out of a workspace's own engine folder before each start.
	Cleared []string
	// Hosts are the engine's own sign-in and model hosts. The egress proxy lets the engine reach
	// them, on port 443, whatever the spec's rules say, and tunnels them unopened, so a
	// subscription's traffic is never read or changed (bot ADR 0099 decision 5).
	Hosts []string
	// Managed is the folder the engine reads its PC's administrator's settings from, before any other and
	// whatever a run turned off.
	Managed string
	// WorkHosts are those of Hosts the engine needs to answer and to renew its login, which are all a
	// confined workspace reaches (LabelConfined). Empty, a confined workspace reaches none of Hosts.
	WorkHosts []string
	// Account is how the engine shares one login folder among workspaces that each have an engine
	// folder of their own (bot ADR 0109). Nil, the engine keeps its login among its conversations or
	// where no sandbox shows it, has no such folder, and no workspace is given its login (bot ADR 0138).
	Account *AccountLogin
	// Records is how the engine keeps the records of its runs apart by their working folder, one of
	// the guest helper's kinds. Empty, it keeps them where they cannot be told apart.
	Records string
}

// AccountLogin is how one engine is pointed at the login folder of an account, bound read-write at
// loginMount beside no other account's.
type AccountLogin struct {
	// Folder is the folder below the account's that the login file is in, empty where it is in the
	// account's itself. An engine that makes a lock beside the folder it keeps its login in has a
	// folder of its own there, so that the lock is one for every workspace.
	Folder string
	// File is the name of the login file. The provider names it to keep it and to see that it
	// changed, and opens it nowhere.
	File string
	// Kept are the engine's own files beside the login, such as one it writes before it renames it
	// over the login, relative to the account's folder, as patterns of filepath.Match.
	Kept []string
	// LockFiles are the files the engine locks, as Kept has files. They hold nothing.
	LockFiles []string
	// Locks are the folders the engine makes as locks, as Kept has files: Claude Code holds a lock by
	// an empty folder.
	Locks []string
	// RenewsAt is the one of the profile's Hosts where the engine renews its login.
	RenewsAt string
	// RenewsWithin is somewhat longer than the engine waits there for an answer before it gives a renewal
	// up, measured against a provider that gives none.
	RenewsWithin time.Duration
	// Variable, where set, is the environment variable that names the login file's folder to the
	// engine. Where it is empty, a link of the login file's name in the engine folder leads there.
	Variable string
	// SignInVariable, where set, names the login file's folder to the engine's sign-in where Variable
	// is empty: a sign-in replaces the link with a file.
	SignInVariable string
	// Settings are the contents of configuration entries the engine is given read-only, by name.
	Settings map[string]string
	// Env is further environment that points the engine at the login.
	Env map[string]string
	// Beside are the contents of the engine's configuration files in the login folder itself, by their path
	// there, each in a folder of its own. The sandbox shows them read-only over whatever is there, so that no
	// Bot on the account configures the engine by them.
	Beside map[string]string
	// RenewsUnder is the folder the engine makes as a lock while it renews the login, relative to the
	// account's folder, where RenewsAt is a host it reaches for its work too.
	RenewsUnder string
	// Console is how the same engine keeps a login of the other kind, nil where it has one kind.
	Console *AccountLogin
}

// claudeConsole is how Claude Code (2.1.358) keeps a login of a Claude Console account that it made no API
// key for: as a profile of Anthropic's configuration folder, whose configuration this is without the
// organization, which the login names itself.
// https://code.claude.com/docs/en/authentication#anthropic-profiles-and-federation-credentials
var claudeConsole = AccountLogin{
	Folder:   "credentials",
	File:     "default.json",
	Kept:     []string{"credentials/default.json.*.tmp"},
	Locks:    []string{"credentials.lock", "configs"},
	RenewsAt: "api.anthropic.com",
	// Claude Code (2.1.358) gives one up after 10 seconds.
	RenewsWithin: 15 * time.Second,
	RenewsUnder:  "credentials.lock",
	// A login of the other kind would go before this one. What is in this folder but the login is cleared
	// before each start.
	Variable: "CLAUDE_SECURESTORAGE_CONFIG_DIR",
	Env:      map[string]string{"ANTHROPIC_CONFIG_DIR": loginMount, "ANTHROPIC_PROFILE": "default"},
	Beside: map[string]string{
		"configs/default.json": `{"version":"1.0","authentication":{"type":"user_oauth","client_id":"` + claudeConsoleClient + `"}}`,
	},
}

// claudeConsoleClient is the public OAuth client Claude Code signs in to a Console account as, which a
// renewal names.
const claudeConsoleClient = "41077d10-94b8-4194-be48-d251e9eb21b4"

// claudeTemp is what Claude Code ends the name of a file with before it renames it.
const claudeTemp = "[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]"

// Profiles are the engines' profiles, by harness. The paths are those of the engines' documentation
// at the versions bot ADR 0099 names.
var Profiles = map[string]Profile{
	ClaudeHarness: {
		Login: ".claude",
		Config: []string{
			"settings.json", "settings.local.json", "CLAUDE.md",
			"agents/", "commands/", "skills/", "plugins/", "hooks/",
		},
		OwnConfig: []string{
			"AGENTS.md", "keybindings.json", "loop.md",
			"output-styles/", "rules/", "themes/", "workflows/",
		},
		Cleared: []string{"remote-settings.json", "scheduled_tasks.json"},
		Hosts:   []string{"api.anthropic.com", "claude.ai", "platform.claude.com"},
		// It signs in at claude.ai, and works and renews its login at the other two.
		WorkHosts: []string{"api.anthropic.com", "platform.claude.com"},
		Managed:   "/etc/claude-code",
		Account: &AccountLogin{
			Folder: "login",
			File:   ".credentials.json",
			Kept: []string{
				"login/.credentials.json.tmp." + claudeTemp, "login/.oauth_refresh.lock.owner", "login/.oauth_refresh.lock.owner.tmp." + claudeTemp,
			},
			Locks:    []string{"login.lock", "login/.oauth_refresh.lock", "login/.storage-write.lock"},
			RenewsAt: "platform.claude.com",
			// Claude Code (2.1.354) gives one up after 30 seconds.
			RenewsWithin: 35 * time.Second,
			Variable:     "CLAUDE_SECURESTORAGE_CONFIG_DIR",
			Console:      &claudeConsole,
		},
		Records: guest.RecordsByFolder,
	},
	"codex": {
		Login:     ".codex",
		Config:    []string{"config.toml", "*.config.toml", "AGENTS.md", "prompts/", "skills/"},
		OwnConfig: []string{"AGENTS.override.md", "hooks.json", "rules/"},
		Hosts:     []string{"api.openai.com", "auth.openai.com", "chatgpt.com"},
		Account: &AccountLogin{
			File:      "auth.json",
			Kept:      []string{".auth-??????"},
			LockFiles: []string{"auth.json.lock", "auth.lock"},
			RenewsAt:  "auth.openai.com",
			// Codex (0.179.0) gives one up after 20 seconds, and after 45 where it was asked to renew first.
			RenewsWithin:   50 * time.Second,
			SignInVariable: "CODEX_HOME",
			Settings: map[string]string{
				// Codex otherwise asks the system's keyring first, which no sandbox shows.
				"config.toml": "cli_auth_credentials_store = \"file\"\n",
				// It warns of an empty file.
				"hooks.json": "{}\n",
			},
		},
		Records: guest.RecordsByFile,
	},
	// opencode keeps its login in the database of its conversations, so a workspace has a folder of its
	// own there and no login (bot ADR 0138). Its configuration folder, ~/.config/opencode, is not bound
	// at all.
	"opencode": {
		Login: ".local/share/opencode",
		Hosts: []string{"opencode.ai", "models.dev"},
	},
	// Antigravity's login is in the OS keyring, which no sandbox shows: it runs on an API key alone
	// until its login is settled (garam#2635), and ~/.gemini is not bound.
	"antigravity": {},
}

// KeyOnly reports whether the engine runs on a model key, or a model that needs none, alone: it keeps its
// login in a folder of the person's, which no workspace is given (bot ADR 0138).
func (p Profile) KeyOnly() bool { return p.Login != "" && p.Account == nil }

// dataHome is the XDG base folder Profile.Login names an engine's data folder below: the person's
// $XDG_DATA_HOME, which defaults to it.
const dataHome = ".local/share"

// HostLogin is where the engine keeps its login folder on the host of the person whose home is home:
// Login below home, but below $XDG_DATA_HOME where Login is in the data folder and the environment
// names one, as the engine itself looks there (opencode's ~/.local/share/opencode). A relative
// XDG_DATA_HOME is ignored, as the XDG Base Directory Specification has it. Empty where Login is.
// Inside the sandbox the folder is always at Login below the workspace's HOME, which names no
// XDG_DATA_HOME.
func (p Profile) HostLogin(home string) string {
	if p.Login == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(p.Login, dataHome+"/"); ok {
		if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
			return filepath.Join(data, rest)
		}
	}

	return filepath.Join(home, p.Login)
}

// WorkConfig are the entries of a work folder that hold configuration an engine or a tool would run
// later: the sandbox binds each that exists read-only (bot ADR 0099 decision 3). Those of git are there at
// every start (readyWork). They are the work folder's own alone: another repository the Bot makes in it, a
// submodule among them, and the object stores it borrows from (alternates) are not kept.
var WorkConfig = []string{
	".claude/", ".mcp.json", ".codex/", "opencode.json", ".opencode/", ".agents/",
	".git/hooks/", ".git/config", ".git/commondir",
}

// profileOf is the profile of the harness the spec names, claude-code's where it names none.
func profileOf(spec v1alpha1.Spec) Profile {
	harness := spec.Labels[HarnessLabel]
	if harness == "" {
		harness = ClaudeHarness
	}

	return Profiles[harness]
}

// configMounts lays the configuration entries out over a folder bound at target from the host folder
// host: each entry that exists is bound read-only over itself, and each literal entry that does not
// is a read-only empty file or folder, so that it cannot be made. A pattern protects the entries that
// match it when the sandbox starts. It answers the binds and the host paths that the empty entries
// make, which bubblewrap creates as their mount points and which the provider removes once the
// sandbox has ended (removePlaceholders). With missing false, an entry that does not exist is left
// as it is.
//
// An entry that is a link is refused: the folder is writable, so a link could be replaced by a file
// the sandbox does not keep, and a bind over it would follow it out of the folder.
//
// An entry below a link is refused alike: the host would follow the link out of the folder.
func configMounts(host, target string, entries []string, empty string, missing bool) (binds, placeholders []string, err error) {
	for _, entry := range entries {
		dir := strings.HasSuffix(entry, "/")
		rel := strings.TrimSuffix(entry, "/")
		for above := filepath.Dir(rel); above != "."; above = filepath.Dir(above) {
			if info, err := os.Lstat(filepath.Join(host, above)); err == nil && info.Mode()&os.ModeSymlink != 0 {
				return nil, nil, fmt.Errorf("%s is a link, which the sandbox cannot keep from being replaced", filepath.Join(host, above))
			}
		}
		matches, err := filepath.Glob(filepath.Join(host, rel))
		if err != nil {
			return nil, nil, fmt.Errorf("the configuration entry %q: %w", entry, err)
		}
		for _, match := range matches {
			info, err := os.Lstat(match)
			if err != nil {
				continue
			}
			name, _ := filepath.Rel(host, match)
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, nil, fmt.Errorf("%s is a link, which the sandbox cannot keep from being replaced", match)
			}
			binds = append(binds, "--ro-bind", match, filepath.Join(target, name))
		}
		if len(matches) > 0 || !missing || strings.ContainsAny(rel, "*?[") {
			continue
		}
		// A missing entry below a missing folder is kept by an empty folder in that folder's place.
		first, kind := rel, dir
		parts := strings.Split(rel, "/")
		for i := 1; i < len(parts); i++ {
			if _, err := os.Lstat(filepath.Join(host, filepath.Join(parts[:i]...))); err != nil {
				first, kind = filepath.Join(parts[:i]...), true
				break
			}
		}
		if slices.Contains(placeholders, filepath.Join(host, first)) {
			continue
		}
		source := filepath.Join(empty, "file")
		if kind {
			source = filepath.Join(empty, "dir")
		}
		binds = append(binds, "--ro-bind", source, filepath.Join(target, first))
		placeholders = append(placeholders, filepath.Join(host, first))
	}

	return binds, placeholders, nil
}

// emptyEntries makes the empty file and folder the missing configuration entries are bound from,
// under dir: dir/file and dir/dir.
func emptyEntries(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(dir, "dir"), 0o500); err != nil && !os.IsExist(err) {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "file"), os.O_CREATE|os.O_RDONLY, 0o400) //nolint:gosec // the provider names the path
	if err != nil {
		return err
	}

	return f.Close()
}

// removePlaceholders removes the mount points bubblewrap made on the host for the missing
// configuration entries of a run that has ended: each that is still an empty file or folder. One
// that holds anything was written by someone outside the sandbox after the run made it, and stays.
func removePlaceholders(paths []string) {
	for _, path := range slices.Backward(paths) {
		info, err := os.Lstat(path)
		switch {
		case err != nil:
		case info.IsDir():
			_ = os.Remove(path) // fails where the folder is not empty
		case info.Mode().IsRegular() && info.Size() == 0:
			_ = os.Remove(path)
		}
	}
}

// EngineManaged reports whether the PC's administrator left settings of the engine. A folder that cannot be
// read may hold some.
func EngineManaged(harness string) bool { return managed(Profiles[harness].Managed) }

func managed(dir string) bool {
	if dir == "" {
		return false
	}
	entries, err := os.ReadDir(dir)

	return len(entries) > 0 || err != nil && !errors.Is(err, fs.ErrNotExist)
}
