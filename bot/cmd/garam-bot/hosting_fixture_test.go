package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-jose/go-jose/v4"
	"k8s.io/apimachinery/pkg/api/meta"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/api/hosting/v1alpha1/reference"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// hostingFixtureVerb makes this test binary the fixture conformance.md's server suite of interface 9
// runs the daemon through: "hosting-fixture --dir DIR serve" serves the daemon's hosting server, and
// every other subcommand is the reference's, which reaches the serving process at its control
// listener or signs with the key in DIR. The suite thereby runs against the daemon's own service and
// server. A daemon has one place and one host child, so the fixture holds a place for each host
// instance the suite makes, each a PC's; --pc is refused as one the daemon cannot model.
const hostingFixtureVerb = "hosting-fixture"

// fixtureIssuer and fixtureKeyID are what the reference's credential subcommand signs with.
const (
	fixtureIssuer = "hosting-reference"
	fixtureKeyID  = "reference"
)

// hostingFixtureIfRequested runs the fixture and exits where the binary was run as it.
func hostingFixtureIfRequested() {
	if len(os.Args) < 2 || os.Args[1] != hostingFixtureVerb {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := hostingFixture(ctx, os.Args[2:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func hostingFixture(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet(hostingFixtureVerb, flag.ContinueOnError)
	global.SetOutput(io.Discard)
	dir := global.String("dir", "", "")
	if err := global.Parse(args); err == nil && *dir != "" && global.Arg(0) == "serve" {
		if err := serveHostingFixture(ctx, *dir, stdout, stderr); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	// The reference's credentials name its own audience where none is asked for.
	if slices.Contains(args, "credential") && !slices.Contains(args, "--audience") {
		args = append(args, "--audience", daemon.HostingAudience)
	}
	return reference.Main(ctx, args, stdout, stderr)
}

// fixtureHost is one workload instance of the fixture.
type fixtureHost struct {
	// svc is the host's place, nil for a workload that is no host.
	svc daemon.Service
	// instance is the host child as svc knows it, and container the process the suite's instance runs.
	instance  string
	container int
	ended     bool
}

type hostingPlaces struct {
	ctx    context.Context
	dir    string
	trust  string
	keys   jose.JSONWebKeySet
	logger *slog.Logger
	offset atomic.Int64
	// noHome holds the Bots, by name, told to have no workspace to put a message's files in.
	noHome sync.Map

	mu    sync.Mutex
	hosts map[string]*fixtureHost
}

func (p *hostingPlaces) now() time.Time { return time.Now().Add(time.Duration(p.offset.Load())) }

func (p *hostingPlaces) Trust() (string, jose.JSONWebKeySet) { return fixtureIssuer, p.keys }

func (p *hostingPlaces) Resolve(subject string) (daemon.HostingSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ok := p.hosts[subject]
	switch {
	case !ok || h.ended:
		return daemon.HostingSession{}, daemon.ErrNoHost
	case h.svc == nil:
		return daemon.HostingSession{}, daemon.ErrNotAHost
	}
	return daemon.HostingSession{Pin: subject + "/" + strconv.Itoa(h.container), Instance: h.instance, Place: h.svc}, nil
}

func serveHostingFixture(ctx context.Context, dir string, stdout, stderr io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	encodedKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	listener, origin, trust, err := daemon.ListenHosting(time.Now())
	if err != nil {
		return err
	}
	places := &hostingPlaces{
		ctx: ctx, dir: dir, trust: string(trust), hosts: map[string]*fixtureHost{},
		logger: slog.New(slog.NewJSONHandler(stderr, nil)),
		keys:   jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: fixtureKeyID, Algorithm: string(jose.ES256)}}},
	}
	started := time.Now().Truncate(time.Second)
	handler, err := daemon.NewHostingHandler(daemon.HostingOptions{
		Places: places, Origin: origin, Logger: places.logger, Now: places.now, Attachments: places,
	})
	if err != nil {
		return err
	}
	control, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	for name, content := range map[string][]byte{
		reference.StartedFile:       []byte(strconv.FormatInt(started.Unix(), 10) + "\n"),
		reference.TrustFile:         trust,
		reference.URLFile:           []byte(origin + "\n"),
		reference.ControlFile:       []byte("http://" + control.Addr().String() + "\n"),
		reference.CredentialKeyFile: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encodedKey}),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			return err
		}
	}
	failed := make(chan error, 2)
	go func() { failed <- daemon.Serve(ctx, listener, handler) }()
	go func() { failed <- daemon.Serve(ctx, control, places.control()) }()
	if err := json.NewEncoder(stdout).Encode(reference.Ready{BaseURL: origin, TrustFile: filepath.Join(dir, reference.TrustFile)}); err != nil {
		return fmt.Errorf("print the ready line: %w", err)
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// control serves the reference's control protocol.
func (p *hostingPlaces) control() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /fixture", func(w http.ResponseWriter, r *http.Request) {
		var args []string
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil || len(args) == 0 {
			http.Error(w, "the body is the subcommand and its arguments, as a JSON array", http.StatusBadRequest)
			return
		}
		answer, err := p.run(args[0], args[1:])
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	})
	return mux
}

func (p *hostingPlaces) run(name string, args []string) (any, error) {
	switch name {
	case "host":
		return p.host(args)
	case "clock":
		if len(args) != 2 || args[0] != "--advance" {
			return nil, errors.New("clock takes --advance DURATION")
		}
		advance, err := time.ParseDuration(args[1])
		if err != nil {
			return nil, err
		}
		p.offset.Add(int64(advance))
		// A place ages its reports on its own tick.
		time.Sleep(1100 * time.Millisecond)
		return struct{}{}, nil
	case "limits":
		return reference.LimitsAnswer{InstanceBurst: daemon.HostingBurst, InstanceEverySeconds: 1}, nil
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("%s takes INSTANCE", name)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	h, ok := p.hosts[args[0]]
	if !ok || h.svc == nil {
		return nil, errors.New("no such host instance")
	}
	switch name {
	case "restart":
		h.instance, h.container = newFixtureInstance(), h.container+1
		h.svc.SetHost(v1alpha1.HostRunning, h.instance, "")
		return reference.InstanceAnswer{Instance: args[0]}, nil
	case "end":
		h.ended = true
		h.svc.SetHost(v1alpha1.HostStopped, "", "the fixture ended the host child")
		return reference.InstanceAnswer{Instance: args[0]}, nil
	}
	if len(args) < 2 {
		return nil, fmt.Errorf("%s takes INSTANCE NAME", name)
	}
	bot := args[1]
	switch name {
	case "assign":
		return struct{}{}, p.assign(h.svc, bot, args[2:])
	case "unassign":
		return struct{}{}, h.svc.DeleteObject(v1alpha1.KindBot, bot, "", daemon.Precondition{})
	case "stop-after-current":
		_, err := h.svc.StopAfterCurrent(bot)
		return struct{}{}, err
	case "start":
		_, err := h.svc.SetStopped(bot, false)
		return struct{}{}, err
	case "activity":
		activity, err := h.svc.Activity(bot)
		if errors.Is(err, daemon.ErrNotFound) {
			return v1alpha1.Activity{Finished: []v1alpha1.FinishedTask{}}, nil
		}
		return activity, err
	case "availability":
		return availability(h.svc, bot)
	case "give-message":
		return giveMessage(h.svc, bot, args[2:])
	case "give-files":
		return p.giveFiles(h.svc, bot, args[2:])
	case "message-steps":
		if len(args) != 3 {
			return nil, errors.New("message-steps takes INSTANCE NAME MESSAGE")
		}
		return h.svc.MessageSteps(p.ctx, bot, args[2], nil, 0)
	case "stop-message":
		if len(args) != 3 {
			return nil, errors.New("stop-message takes INSTANCE NAME MESSAGE")
		}
		_, err := h.svc.StopMessage(bot, args[2])
		return struct{}{}, err
	}
	return nil, fmt.Errorf("unknown subcommand %q", name)
}

// host makes a workload instance: a host of a place of its own, or with --none one that is no host.
func (p *hostingPlaces) host(args []string) (any, error) {
	kind := v1alpha1.PlacePC
	if len(args) == 2 && args[1] == "--pc" {
		return cannotModel("every place the daemon serves is a PC, so there is no host of another place " +
			"to hold the case's control"), nil
	}
	if len(args) != 1 || args[0] == "" {
		return nil, errors.New("host takes NAMESPACE and --pc, or --none")
	}
	id := newFixtureInstance()
	h := &fixtureHost{}
	if args[0] != "--none" {
		svc, err := daemon.NewService(daemon.Options{
			Namespace: args[0], Kind: kind, StateDir: filepath.Join(p.dir, "places", id), Logger: p.logger, Now: p.now,
		})
		if err != nil {
			return nil, err
		}
		h.svc, h.instance = svc, newFixtureInstance()
		svc.SetHost(v1alpha1.HostRunning, h.instance, "")
		go svc.Run(p.ctx)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hosts[id] = h
	return reference.InstanceAnswer{Instance: id}, nil
}

// assign declares the Bot at the place, or declares it again changed until it has the generation
// asked for. A Bot with --binding is one that controller declared.
func (p *hostingPlaces) assign(svc daemon.Service, name string, args []string) error {
	flags := flag.NewFlagSet("assign", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	generation := flags.Int64("generation", 1, "")
	binding := flags.String("binding", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 || *generation < 1 {
		return errors.New("assign takes INSTANCE NAME, --generation N and --binding NAME")
	}
	labels := map[string]string{}
	if *binding != "" {
		labels[declaration.LabelManagedBy] = *binding
		_, _, err := svc.PutBinding(*binding, v1alpha1.Binding{
			Name: *binding, BotTokenURL: "https://controller.fixture.invalid/" + *binding, Trust: p.trust,
		}, daemon.Precondition{})
		if err != nil {
			return err
		}
	}
	for revision := 0; ; revision++ {
		body, err := json.Marshal(map[string]any{
			"apiVersion": declaration.GroupVersion.String(), "kind": "Bot",
			"metadata": map[string]any{"name": name, "labels": labels},
			"spec": map[string]any{
				"persona": map[string]any{"role": strings.Repeat("A Bot the fixture assigns. ", 1+revision)},
				"agent":   map[string]any{"harness": "reference"},
			},
		})
		if err != nil {
			return err
		}
		entry, _, err := svc.PutObject(v1alpha1.KindBot, name, body, daemon.Precondition{})
		if err != nil {
			return err
		}
		var put declaration.Bot
		if err := json.Unmarshal(entry.Object, &put); err != nil {
			return err
		}
		if put.Generation >= *generation {
			return nil
		}
	}
}

// availability is the Bot's Available condition as the place writes it (DMN-2).
func availability(svc daemon.Service, name string) (any, error) {
	entry, err := svc.Object(v1alpha1.KindBot, name)
	if err != nil {
		return nil, err
	}
	var bot declaration.Bot
	if err := json.Unmarshal(entry.Object, &bot); err != nil {
		return nil, err
	}
	condition := meta.FindStatusCondition(bot.Status.Conditions, v1alpha1.ConditionAvailable)
	if condition == nil {
		return nil, errors.New("the Bot has no Available condition")
	}
	return reference.AvailabilityAnswer{
		Available: condition.Status == "True", Reason: condition.Reason,
		ObservedGeneration: condition.ObservedGeneration, Message: condition.Message,
	}, nil
}

var _ daemon.HostingPlaces = (*hostingPlaces)(nil)

// giveMessage gives the Bot a message under the identifier args[0] with the variables NAME=VALUE the
// rest name, as interface 12's MSG-9 gives them.
func giveMessage(svc daemon.Service, name string, args []string) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("give-message takes INSTANCE NAME MESSAGE and NAME=VALUE pairs")
	}
	env := map[string]string{}
	for _, pair := range args[1:] {
		variable, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("a variable is NAME=VALUE")
		}
		env[variable] = value
	}
	_, err := svc.GiveMessage(name, args[0], v1alpha1.NewMessage{Content: "a message the conformance suite gives", Environment: env})
	return struct{}{}, err
}

// fixtureHome is the workspace the fixture puts no file in: it answers where each file would be, as a
// provider's write would leave it, and has none for a Bot told to have no home.
var _ daemon.Attachments = (*hostingPlaces)(nil)

func (p *hostingPlaces) Deliver(_ context.Context, bot, message string, files []v1alpha1.MessageFile) ([]hosting.MessageFile, error) {
	if v, _ := p.noHome.Load(bot); v == true {
		return nil, daemon.ErrNoHome
	}
	put := make([]hosting.MessageFile, len(files))
	for i, f := range files {
		put[i] = hosting.MessageFile{Name: f.Name, Type: f.Type, Size: int64(len(f.Data)), Path: hosting.FilePath(message, f.Name)}
	}
	return put, nil
}

// giveFiles gives the Bot a message under the identifier args[0] with the files NAME=CONTENT the rest
// name, as interface 12's MSG-10 gives them, and with --no-home makes the Bot one that has no
// workspace to put them in.
func (p *hostingPlaces) giveFiles(svc daemon.Service, name string, args []string) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("give-files takes INSTANCE NAME MESSAGE, --no-home and NAME=CONTENT pairs")
	}
	var files []v1alpha1.MessageFile
	p.noHome.Store(name, false)
	for _, pair := range args[1:] {
		if pair == "--no-home" {
			p.noHome.Store(name, true)
			continue
		}
		file, content, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, errors.New("a file is NAME=CONTENT")
		}
		files = append(files, v1alpha1.MessageFile{Name: file, Data: []byte(content)})
	}
	_, err := svc.GiveMessage(name, args[0], v1alpha1.NewMessage{Content: "a message the conformance suite gives", Files: files})
	return struct{}{}, err
}
