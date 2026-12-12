package loginrun

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
)

// execRunner runs the stand-in engine of a test on the host, with the run's home as its HOME and
// the stand-ins' folder first on its PATH, with no sandbox: the sandbox is the host_linux test's.
type execRunner struct{ bin string }

func (r execRunner) start(c engineRun) (engineProc, error) {
	cmd := exec.Command(filepath.Join(r.bin, c.argv[0]), c.argv[1:]...)
	cmd.Env = []string{"HOME=" + c.home, "PATH=" + r.bin + ":/usr/bin:/bin", "STAND_IN_HOME=" + c.home}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.stdin, c.stdout, c.stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execProc{cmd: cmd}, nil
}

type execProc struct{ cmd *exec.Cmd }

func (p *execProc) Wait() (int, error) {
	err := p.cmd.Wait()
	if p.cmd.ProcessState != nil {
		return p.cmd.ProcessState.ExitCode(), nil
	}
	return 0, err
}
func (p *execProc) Kill() { _ = p.cmd.Process.Kill() }

func jwtOf(sub string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(`{"iss":"https://auth.example","sub":"`+sub+`"}`)) + "." + enc([]byte("sig"))
}

// standInCodex is a codex that signs in by device code and answers a call where its login is the
// owner's.
func standInCodex(t *testing.T, sub string) (bin, authorise string) {
	t.Helper()
	bin, authorise = t.TempDir(), filepath.Join(t.TempDir(), "authorised")
	script := `#!/bin/sh
case "$1" in
login)
  printf '\033[1mFollow these steps\033[0m\n   https://auth.example/codex/device\n  Enter this one-time code\n   WXYZ-12345\n'
  while [ ! -e "` + authorise + `" ]; do sleep 0.05; done
  mkdir -p "$HOME/.codex"
  printf '{"tokens":{"id_token":"` + jwtOf(sub) + `","refresh_token":"r"}}' > "$HOME/.codex/auth.json"
  ;;
exec)
  if grep -q '` + jwtOf("owner") + `' "$HOME/.codex/auth.json"; then echo OK; else echo "401 Unauthorized" >&2; exit 1; fi
  ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755)) //nolint:gosec // a test's stand-in
	return bin, authorise
}

func newCodex(t *testing.T, bin string) (*engineHarness, string) {
	t.Helper()
	store := t.TempDir()
	return &engineHarness{name: "codex", kind: engineKinds["codex"], store: store, log: nil, run: execRunner{bin: bin}, renew: func(context.Context, string, string) (bool, error) { return false, nil }}, store
}

func TestEngine_ADeviceSignInShowsItsAddressAndCodeThenWritesAVerifiedLogin(t *testing.T) {
	bin, authorise := standInCodex(t, "owner")
	h, store := newCodex(t, bin)
	h.log = discardLogger()

	check, err := h.Check(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.TokenNone, check.Token)

	run, err := h.SignIn(context.Background())
	require.NoError(t, err)
	device, ok := run.(daemon.LoginDeviceSignIn)
	require.True(t, ok)
	assert.Equal(t, "https://auth.example/codex/device", device.URL(), "LOGIN-5")
	assert.Equal(t, "WXYZ-12345", device.UserCode())
	assert.NoFileExists(t, filepath.Join(store, "codex", "auth.json"), "nothing is written before the person authorises")

	require.NoError(t, os.WriteFile(authorise, nil, 0o600))
	verifying := false
	digest, err := device.Wait(func() { verifying = true })
	require.NoError(t, err)
	assert.True(t, verifying)
	assert.NotEmpty(t, digest)

	got, err := h.Check(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.TokenPresent, got.Token)
	assert.Equal(t, digest, got.Digest)
	assert.FileExists(t, filepath.Join(store, "codex", "auth.json"))
	assert.FileExists(t, filepath.Join(store, "codex", ".account"))

	verdict, err := h.Verify(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictVerified, verdict.Verdict, "LOGIN-2")
}

func TestEngine_ALoginTheProviderRefusesIsNotWritten(t *testing.T) {
	bin, authorise := standInCodex(t, "someone-else")
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	run, err := h.SignIn(context.Background())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(authorise, nil, 0o600))
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	require.Error(t, err, "LOGIN-4")
	assert.NotContains(t, err.Error(), "401", "LOGIN-7: no part of the engine's output")
	assert.NoDirExists(t, filepath.Join(store, "codex"), "LOGIN-4: the store is as it was")
}

func TestEngine_EndingASignInKillsItsRunAndRemovesItsFolder(t *testing.T) {
	bin, _ := standInCodex(t, "owner")
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	run, err := h.SignIn(context.Background())
	require.NoError(t, err)
	home := run.(*deviceSignIn).home
	assert.True(t, run.End(), "LOGIN-8")
	assert.NoDirExists(t, home)
	assert.NoDirExists(t, filepath.Join(store, "codex"))
}

func TestEngine_ASignInThatShowsNoCodeFails(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\necho nothing to see\n"), 0o755)) //nolint:gosec // a test's stand-in
	h, _ := newCodex(t, bin)
	h.log = discardLogger()
	_, err := h.SignIn(context.Background())
	require.Error(t, err)
}

func TestEngine_AVerificationReadsTheRefusalFromTheEngineAlone(t *testing.T) {
	bin, _ := standInCodex(t, "owner")
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	require.NoError(t, os.MkdirAll(filepath.Join(store, "codex"), 0o700))
	// A store whose login is another account's than the call accepts: the engine answers 401.
	auth := `{"tokens":{"id_token":"` + jwtOf("other") + `"}}`
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", "auth.json"), []byte(auth), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", ".account"), []byte("https://auth.example|other"), 0o600))
	got, err := h.Verify(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictRefused, got.Verdict, "LOGIN-2")
	assert.Empty(t, got.Reason)
}

func TestEngine_ARunPastItsDeadlineIsInconclusive(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nexit 3\n"), 0o755)) //nolint:gosec // a test's stand-in
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	require.NoError(t, os.MkdirAll(filepath.Join(store, "codex"), 0o700))
	auth := `{"tokens":{"id_token":"` + jwtOf("owner") + `"}}`
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", "auth.json"), []byte(auth), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", ".account"), []byte("https://auth.example|owner"), 0o600))
	got, err := h.Verify(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictInconclusive, got.Verdict, "LOGIN-2: no verdict is not a refusal")
	assert.Equal(t, "the call exited 3", got.Reason)
}

func TestLineSink_KeepsTheFirstAddressAndCodeAlone(t *testing.T) {
	var s lineSink
	both := make(chan struct{})
	s.onBoth = func() { close(both) }
	_, _ = io.WriteString(&s, "visit \x1b]8;;https://a.example/device\x07here\x1b]8;;\x07 and https://b.example/x\r\nsecret-token-AAAA-BBBBB?\n")
	_, _ = io.WriteString(&s, "code: ABCD-1234\nlater: EFGH-5678\n")
	select {
	case <-both:
	case <-time.After(time.Second):
		t.Fatal("no address and code")
	}
	assert.Equal(t, "https://a.example/device", s.address())
	assert.Equal(t, "ABCD-1234", s.userCode())
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestEngine_ASignInThatShowsNoAddressInTimeIsEnded(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755)) //nolint:gosec // a test's stand-in
	h, _ := newCodex(t, bin)
	h.log = discardLogger()
	h.showWithin = 200 * time.Millisecond
	started := time.Now()
	_, err := h.SignIn(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "in time")
	assert.Less(t, time.Since(started), 10*time.Second, "the run is killed, not waited for")
}

func TestEngine_ASignInNobodyAuthorisesInTimeEndsAndWritesNothing(t *testing.T) {
	bin, _ := standInCodex(t, "owner")
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	h.authoriseWithin = 200 * time.Millisecond
	run, err := h.SignIn(context.Background())
	require.NoError(t, err)
	home := run.(*deviceSignIn).home
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() { t.Fatal("nothing was authorised") })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not authorised in time")
	assert.NoDirExists(t, home)
	assert.NoDirExists(t, filepath.Join(store, "codex"))
}

func TestEngine_AVerificationRenewsTheStoreFirstAndGivesTheEngineNoRefreshToken(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
if grep -q r-secret "$HOME/.codex/auth.json"; then echo "401 Unauthorized" >&2; exit 1; fi
echo OK
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755)) //nolint:gosec // a test's stand-in
	h, store := newCodex(t, bin)
	h.log = discardLogger()
	renewed := 0
	h.renew = func(_ context.Context, harness, dir string) (bool, error) {
		renewed++
		assert.Equal(t, "codex", harness)
		assert.Equal(t, store, dir)
		return true, nil
	}
	require.NoError(t, os.MkdirAll(filepath.Join(store, "codex"), 0o700))
	auth := `{"tokens":{"id_token":"` + jwtOf("owner") + `","refresh_token":"r-secret"}}`
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", "auth.json"), []byte(auth), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(store, "codex", ".account"), []byte("https://auth.example|owner"), 0o600))

	got, err := h.Verify(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictVerified, got.Verdict, "the engine's copy held no refresh token")
	assert.Equal(t, 1, renewed)
	stored, err := os.ReadFile(filepath.Join(store, "codex", "auth.json"))
	require.NoError(t, err)
	assert.Contains(t, string(stored), "r-secret", "the store keeps the refresh token")
}

func TestEngine_AnAccountSignInHandsTheVerifiedLoginToKeepAndLeavesTheStore(t *testing.T) {
	bin, authorise := standInCodex(t, "owner")
	h, store := newCodex(t, bin)
	h.log = discardLogger()

	var kept string
	run, err := h.SignInAccount(context.Background(), func(dir string) error {
		_, err := os.Stat(filepath.Join(dir, "auth.json"))
		kept = dir
		return err
	})
	require.NoError(t, err)
	device := run.(daemon.LoginDeviceSignIn)
	require.NoError(t, os.WriteFile(authorise, nil, 0o600))
	digest, err := device.Wait(func() {})
	require.NoError(t, err)
	assert.Empty(t, digest, "ACCT-5: no digest of the engine's own login")
	assert.NotEmpty(t, kept, "keep took the login")
	assert.NoFileExists(t, filepath.Join(store, "codex", "auth.json"), "ACCT-5: the engine's own login is not written")
}

func TestEngine_AnAccountSignInTheProviderRefusesIsNotKept(t *testing.T) {
	bin, authorise := standInCodex(t, "stranger")
	h, _ := newCodex(t, bin)
	h.log = discardLogger()

	called := false
	run, err := h.SignInAccount(context.Background(), func(string) error { called = true; return nil })
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(authorise, nil, 0o600))
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	require.Error(t, err)
	assert.False(t, called)
}
