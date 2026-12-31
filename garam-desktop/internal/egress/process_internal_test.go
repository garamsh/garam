package egress

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/garamsh/sluice/sealed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// A gateway that takes a call and never answers would hold every later
// change of a secret back, a key taken back from a bot among them.
func TestGateway_ACallThatIsNeverAnsweredEnds(t *testing.T) {
	copies := []secret.Copy{{Bot: "ann", Value: "v", Binding: secret.Binding{Secret: "s", Gateway: "g", Placeholder: "p", Sites: []string{"api.github.com"}}}}
	set := func(ctx context.Context, g *Gateway) error { _, err := g.Set(ctx, copies, nil); return err }
	for silent, call := range map[string]func(context.Context, *Gateway) error{
		"/v1/health": func(ctx context.Context, g *Gateway) error {
			_, err := g.Ready(ctx)
			return err
		},
		"/v1/keys":  set,
		"/v1/table": set,
		"/v1/workspaces/" + egresssocket.ID("ann") + "/ca": set,
		"/v1/records": func(ctx context.Context, g *Gateway) error { _, err := g.Usage(ctx, g.dir, "", 0); return err },
	} {
		t.Run(silent, func(t *testing.T) {
			dir, err := os.MkdirTemp("", "eg")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
			l, err := net.Listen("unix", egresssocket.Control(dir))
			require.NoError(t, err)
			key, err := ecdh.X25519().GenerateKey(rand.Reader)
			require.NoError(t, err)
			over := make(chan struct{})
			srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case silent:
					<-over
				case "/v1/keys":
					pub := key.PublicKey().Bytes()
					_ = json.NewEncoder(w).Encode(egressapi.Keys{Keys: []egressapi.Key{{ID: sealed.KeyID(pub), PublicKey: pub}}})
				default:
					w.WriteHeader(http.StatusNoContent)
				}
			})}
			go func() { _ = srv.Serve(l) }()
			t.Cleanup(func() { close(over); _ = srv.Close() })
			g := New(dir, func(context.Context, string) ([]netip.Addr, error) { return nil, nil })
			require.Equal(t, callLimit, g.limit)
			g.limit = 50 * time.Millisecond

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			require.ErrorIs(t, call(ctx, g), ErrUnreachable)
			assert.NoError(t, ctx.Err(), "it ended by itself")
		})
	}
}

func TestFindBeside_TakesThePackagesProgramBeforeOneBesideTheApp(t *testing.T) {
	root := t.TempDir()
	self := filepath.Join(root, "usr", "bin", "garam-desktop")
	installed := filepath.Join(root, "usr", "lib", "garam", Binary)
	beside := filepath.Join(root, "usr", "bin", Binary)
	_, ok := findBeside(self)
	assert.False(t, ok, "no program is there")

	require.NoError(t, os.MkdirAll(filepath.Dir(beside), 0o755))
	require.NoError(t, os.WriteFile(beside, nil, 0o755))
	found, ok := findBeside(self)
	require.True(t, ok)
	assert.Equal(t, beside, found)

	require.NoError(t, os.MkdirAll(filepath.Dir(installed), 0o755))
	require.NoError(t, os.WriteFile(installed, nil, 0o755))
	found, ok = findBeside(self)
	require.True(t, ok)
	assert.Equal(t, installed, found)
}

// fakeGatewayEnv makes the test binary act as the gateway: it answers
// every request on the control socket its --control names, and exits
// after the lifetime the variable holds.
const fakeGatewayEnv = "EGRESS_FAKE_GATEWAY_LIFETIME"

// KeeperProgramEnv and KeeperDirEnv make the test binary act as a keeper of the program and the
// generation's folder they name, as a unit starts one.
const (
	KeeperProgramEnv = "EGRESS_TEST_KEEPER_PROGRAM"
	KeeperDirEnv     = "EGRESS_TEST_KEEPER_DIR"
)

func TestMain(m *testing.M) {
	if program := os.Getenv(KeeperProgramEnv); program != "" {
		keeper, err := NewKeeper(program, os.Getenv(KeeperDirEnv), slog.New(slog.NewTextHandler(os.Stderr, nil)))
		if err == nil {
			err = keeper.Run(context.Background())
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	if lifetime := os.Getenv(fakeGatewayEnv); lifetime != "" {
		d, _ := time.ParseDuration(lifetime)
		var control string
		for i, a := range os.Args {
			if a == "--control" && i+1 < len(os.Args) {
				control = os.Args[i+1]
			}
		}
		_ = os.Remove(control)
		l, err := net.Listen("unix", control)
		if err != nil {
			os.Exit(2)
		}
		go func() {
			_ = http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
		}()
		time.Sleep(d)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestProcessKeep_StartsTheGatewayAgainWhenItExits(t *testing.T) {
	t.Setenv(fakeGatewayEnv, "500ms")
	restartAfter, restartMax = 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { restartAfter, restartMax = time.Second, time.Minute })
	self, err := os.Executable()
	require.NoError(t, err)
	dir, err := os.MkdirTemp("", "egk")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	p := NewProcess(self, dir, dir, slog.New(slog.DiscardHandler))

	ctx, cancel := context.WithCancel(context.Background())
	var starts, again atomic.Int32
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		p.Keep(ctx, func(_ context.Context, restarted bool) {
			starts.Add(1)
			if restarted {
				again.Add(1)
				cancel()
			}
		})
	}()
	select {
	case <-finished:
	case <-time.After(20 * time.Second):
		t.Fatal("Keep did not start the gateway again")
	}
	assert.GreaterOrEqual(t, starts.Load(), int32(2))
	assert.Equal(t, int32(1), again.Load())
}

func TestProcessKeep_StopsWithTheContextWhereTheGatewayCannotStart(t *testing.T) {
	restartAfter, restartMax = 10*time.Millisecond, 10*time.Millisecond
	t.Cleanup(func() { restartAfter, restartMax = time.Second, time.Minute })
	p := NewProcess(filepath.Join(t.TempDir(), "missing"), t.TempDir(), t.TempDir(), slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		p.Keep(ctx, func(context.Context, bool) { t.Error("up called for a gateway that never ran") })
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("Keep outlived its context")
	}
}
