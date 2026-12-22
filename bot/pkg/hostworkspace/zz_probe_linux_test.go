package hostworkspace

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestZZProbeLink(t *testing.T) {
	for _, harness := range []string{ClaudeHarness, "codex"} {
		for _, when := range []string{"before", "during"} {
			for _, content := range []string{"plain", "login", "missing"} {
				t.Run(harness+"/"+when+"/"+content, func(t *testing.T) {
					e := realEngineOf(t, harness)
					own := aProvider(t)
					p := e.aPlaceOf(t, harness, own)
					raw, err := json.Marshal(e.expired)
					require.NoError(t, err)
					account := filepath.Join(p.cfg.Logins, harness, DefaultAccount)
					writeFiles(t, account, map[string]string{e.file: string(raw)})
					running(t, p, "victim", engineSpec(harness, DefaultAccount))
					victim := filepath.Join(p.cfg.dir("victim"), "data", "victim")
					switch content {
					case "plain":
						require.NoError(t, os.WriteFile(victim, []byte("mine"), 0o600))
					case "login":
						require.NoError(t, os.WriteFile(victim, raw, 0o600))
					}
					swap := func() {
						require.NoError(t, os.Remove(filepath.Join(account, e.file)))
						require.NoError(t, os.Symlink(v1alpha1.DataPath+"/victim", filepath.Join(account, e.file)))
					}
					if when == "before" {
						swap()
					} else {
						own.onRenew = func() { own.onRenew = nil; swap() }
					}
					err = e.answers(t, p, "victim")
					s := "nil"
					if err != nil { s = err.Error(); if len(s) > 300 { s = s[len(s)-300:] } }
					t.Logf("answers: %s renewed=%d", s, own.renewed)
					got, err := os.ReadFile(victim)
					t.Logf("victim changed=%v err=%v len=%d", string(got) != string(raw) && string(got) != "mine", err, len(got))
					info, err := os.Lstat(filepath.Join(account, e.file))
					require.NoError(t, err)
					t.Logf("login file mode %v", info.Mode())
				})
			}
		}
	}
}

func TestZZProbeLock(t *testing.T) {
	e := realEngineOf(t, ClaudeHarness)
	for _, lock := range []string{"login.lock", "login/.credentials.json.lock"} {
		for _, age := range []time.Duration{0, -time.Hour, 24 * time.Hour, 10 * 365 * 24 * time.Hour} {
			t.Run(lock+age.String(), func(t *testing.T) {
				own := aProvider(t)
				p := e.aPlaceOf(t, ClaudeHarness, own)
				raw, _ := json.Marshal(e.expired)
				account := filepath.Join(p.cfg.Logins, ClaudeHarness, DefaultAccount)
				writeFiles(t, account, map[string]string{e.file: string(raw)})
				running(t, p, "w", engineSpec(ClaudeHarness, DefaultAccount))
				dir := filepath.Join(account, lock)
				require.NoError(t, os.MkdirAll(dir, 0o700))
				at := time.Now().Add(age)
				require.NoError(t, os.Chtimes(dir, at, at))
				began := time.Now()
				err := e.answers(t, p, "w")
				s := "nil"
				if err != nil { s = err.Error(); if len(s) > 300 { s = s[len(s)-300:] } }
				t.Logf("after %s: %s renewed=%d", time.Since(began), s, own.renewed)
				out, _ := exec.Command("ls", "-laR", "--time-style=full-iso", account).CombinedOutput()
				t.Logf("%s", out)
			})
		}
	}
}
