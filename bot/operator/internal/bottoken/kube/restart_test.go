package kube_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/keypins"
	pinskube "github.com/garamsh/garam/bot/operator/internal/keypins/kube"
)

// trustFile is the trust bundle as the place mounts it in a bot's Pod.
type trustFile string

// The file is replaced whole, as the kubelet replaces a mounted ConfigMap's: a process reading it
// while it is written would fail attempts that take none of the test's time.
func (f trustFile) Publish(_ context.Context, bundle []byte) error {
	next := string(f) + ".next"
	if err := os.WriteFile(next, bundle, 0o600); err != nil {
		return err
	}
	return os.Rename(next, string(f))
}

// front is the address the bot's process keeps over a restart. It is listened at for the whole test, so
// nothing else takes it while no connector runs, and it joins each connection to the connector behind it.
type front struct {
	listener net.Listener
	behind   atomic.Pointer[string]
}

func newFront(t *testing.T) *front {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	f := &front{listener: listener}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.join(conn)
		}
	}()
	return f
}

// join closes conn where no connector runs, as a port nothing listens at refuses it.
func (f *front) join(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	behind := f.behind.Load()
	if behind == nil {
		return
	}
	connector, err := net.Dial("tcp", *behind)
	if err != nil {
		return
	}
	defer func() { _ = connector.Close() }()
	go func() {
		_, _ = io.Copy(connector, conn)
		_ = connector.Close()
	}()
	_, _ = io.Copy(conn, connector)
}

// connector serves a connector behind the front, its pins in stores, and answers what stops it.
func (f *front) connector(t *testing.T, namespace string, bots applied, trust trustFile, stores keypins.Stores) func() {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	service := &service{}
	tokens := bottoken.NewService(bottoken.Config{
		Record: record, Namespaces: []string{namespace},
		Keys: kube.Keys{Kube: clientset}, Bots: bots, Pods: kube.Pods{Kube: clientset}, Trust: trust, Pins: stores,
		Delegation: &delegation{subject: &service.subject}, GaramAudience: "https://garam.example/api",
		DNSNames: []string{"localhost"},
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tokens.Serve(ctx, listener) }()
	behind := listener.Addr().String()
	f.behind.Store(&behind)
	return func() {
		f.behind.Store(nil)
		cancel()
		require.NoError(t, <-done)
	}
}

// A bot's process whose token garam refused while the connector was down has one again within a minute of
// the next connector's start, on the credential it had: the kubelet replaces none (garam#3389). The process
// is garam-bot's own, and its waits are counted rather than waited.
func TestService_ABotHasATokenWithinAMinuteOfTheConnectorsRestart(t *testing.T) {
	for name, test := range map[string]struct {
		kept bool
		// down is how long no connector answers.
		down time.Duration
	}{
		"a restart of 5 seconds":               {true, 5 * time.Second},
		"a restart of 40 seconds":              {true, 40 * time.Second},
		"a restart of 5 minutes":               {true, 5 * time.Minute},
		"control: a connector keeping no pins": {false, 5 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			namespace := newNamespace(t)
			bots := applied{{Namespace: namespace, Name: miraName}: {
				DeclarationID: declarationID, UID: createWorkload(t, namespace, miraName, true)}}
			_, err := clientset.CoreV1().Secrets(namespace).Create(t.Context(), &corev1.Secret{Name: "pins"}, metav1.CreateOptions{})
			require.NoError(t, err)
			stores := func() keypins.Stores {
				if !test.kept {
					return nil
				}
				return pinskube.NewStores(clientset, namespace, []string{"pins"}, "bot-token")
			}
			if test.kept {
				// The pins began before the process's credential was issued.
				_, err := keypins.Open(t.Context(), stores()[0], func() time.Time { return time.Now().Add(-time.Minute) })
				require.NoError(t, err)
			}
			dir := t.TempDir()
			trust := trustFile(filepath.Join(dir, "ca.crt"))
			front := newFront(t)
			stop := front.connector(t, namespace, bots, trust, stores())
			// The trust is published just before the connector answers.
			published := func() {
				require.Eventually(t, func() bool {
					_, err := os.Stat(string(trust))
					return err == nil
				}, 5*time.Second, 5*time.Millisecond)
			}
			published()
			credentialFile := filepath.Join(dir, "credential")
			require.NoError(t, os.WriteFile(credentialFile,
				[]byte(podToken(t, namespace, miraName, "mira-0", bottoken.DefaultAudience)), 0o600))
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			require.NoError(t, err)

			var source *bot.TokenSource
			var waited, upAt time.Duration
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			state := "running"
			_, port, err := net.SplitHostPort(front.listener.Addr().String())
			require.NoError(t, err)
			// wait stands for the process's waits: it moves the test's time on by each and does what falls in it.
			source, err = bot.NewTokenSource("https://localhost:"+port, string(trust), credentialFile, key, time.Now,
				func(ctx context.Context, d time.Duration) error {
					switch state {
					case "running":
						assert.NotEmpty(t, source.Token(), "control: the process has a token before the restart")
						stop()
						// The credential's iat is in whole seconds, and the next connector starts in a later one.
						time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
						source.Refused(source.Token())
						state = "down"
						return nil
					case "down":
						if waited += d; waited >= test.down {
							require.NoError(t, os.Remove(string(trust)))
							stop = front.connector(t, namespace, bots, trust, stores())
							published()
							state, upAt = "up", test.down
						}
						return nil
					}
					if source.Token() != "" || waited-upAt > 2*time.Minute {
						cancel()
						return ctx.Err()
					}
					waited += d
					return nil
				})
			require.NoError(t, err)
			source.Run(ctx, func(error) {})
			stop()

			if !test.kept {
				assert.Empty(t, source.Token(), "the credential is refused until the kubelet replaces it")
				return
			}
			assert.NotEmpty(t, source.Token())
			assert.LessOrEqual(t, waited-upAt, time.Minute, "how long after the restart the token is held")
		})
	}
}
