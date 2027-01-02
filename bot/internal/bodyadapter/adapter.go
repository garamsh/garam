// Package bodyadapter serves the agent interface, v1alpha1, for a bot that runs on Adam's body: it
// speaks interface 2 to the bot's process through internal/agentserver, and Adam's Body contract to
// the body's core (ADR 0153).
//
// A task is one input of the body's brain, whose key is the task's name, and it ends with the text
// that answers that input. When a task has ended the body is halted, the processes it left in its
// computer are ended, and the body goes on.
package bodyadapter

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	bodyv1 "github.com/garamsh/adam/sdk/go/contract/adam/body/v1beta1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/agentserver"
	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

// harnessName is the harness's name in a bot's declaration.
const harnessName = "adam"

// The times of the Body contract's word on a hung core: it is asked every 5 seconds, and one that did
// not answer for 15 is hung.
const (
	statusEvery = 5 * time.Second
	hungAfter   = 15 * time.Second
	// startWithin is how long a core that never answered is given, as it starts beside the adapter.
	startWithin = 2 * time.Minute
)

// Config is what an Adapter is made of.
type Config struct {
	// Folder is the body's: its volume, with a folder for each conversation and the name of the open one.
	Folder string
	// Connect reaches the core of an open conversation.
	Connect Connect
	// Computer is the body's computer.
	Computer Computer
	// Spec is the body's spec as the place wrote it, without the bot's instructions (ReadSpec).
	Spec *bodyv1.Spec
	// Version is this program's, as INFO-1 answers it.
	Version string
	// Hung is called once, when the core has not answered for too long. Nil does nothing.
	Hung func()
	// Log receives what the adapter reports of itself, never a token. Nil discards.
	Log *slog.Logger

	// StatusEvery, HungAfter and StartWithin are the times above where zero.
	StatusEvery, HungAfter, StartWithin time.Duration
	// ConnectWithin is how long a turn waits for the spec's connections, connectWithin where zero.
	ConnectWithin time.Duration
	// ChangeWithin bounds each half of a change of conversation, changeWithin where zero.
	ChangeWithin time.Duration
	// LeftWithin is how long a turn waits for the turn before to be ended behind, leftWithin where
	// zero.
	LeftWithin time.Duration
}

// Adapter is the harness of a body.
type Adapter struct {
	cfg     Config
	folders folders
	hung    chan struct{}
	once    sync.Once

	// changing is held while a conversation is opened, closed or removed.
	changing sync.Mutex
	// now is the open conversation, nil where none is.
	now atomic.Pointer[opened]
	// settled is whether nothing runs that a task of the open conversation started, as far as this process
	// has seen it. One that starts beside an open conversation has seen nothing.
	settled atomic.Bool
}

var _ agentserver.Harness = (*Adapter)(nil)

// New returns an Adapter, which goes on with the conversation that is open. Its Watch is the caller's to run.
func New(cfg Config) (*Adapter, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.StatusEvery == 0 {
		cfg.StatusEvery = statusEvery
	}
	if cfg.HungAfter == 0 {
		cfg.HungAfter = hungAfter
	}
	if cfg.StartWithin == 0 {
		cfg.StartWithin = startWithin
	}
	if cfg.ConnectWithin == 0 {
		cfg.ConnectWithin = connectWithin
	}
	if cfg.LeftWithin == 0 {
		cfg.LeftWithin = leftWithin
	}
	if cfg.ChangeWithin == 0 {
		cfg.ChangeWithin = changeWithin
	}
	if err := refuseEarlier(cfg.Folder); err != nil {
		return nil, err
	}
	a := &Adapter{cfg: cfg, folders: newFolders(cfg.Folder), hung: make(chan struct{})}
	folder, err := conversationfolder.Current(cfg.Folder)
	if errors.Is(err, conversationfolder.ErrName) {
		// No program runs on what is no name, so nothing is open.
		cfg.Log.Error("the open conversation is not named", "error", err)
		return a, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read which conversation is open: %w", err)
	}
	if folder == "" {
		return a, nil
	}
	now, err := a.join(folder)
	if err != nil {
		return nil, err
	}
	a.now.Store(now)

	return a, nil
}

// Watch asks the core of the open conversation for its status until ctx ends or the core hangs, which it
// says to Config.Hung and to the running task. It deletes the folders that are due too.
func (a *Adapter) Watch(ctx context.Context) {
	limit, answered := a.cfg.StartWithin, time.Now()
	unknown := false
	var watched *opened
	var swept time.Time
	for {
		if time.Since(swept) >= sweepEvery {
			a.sweep(ctx)
			swept = time.Now()
		}
		now := a.now.Load()
		if now != watched {
			watched, limit, answered = now, a.cfg.StartWithin, time.Now()
		}
		var err error
		if now != nil && !now.leaving.Load() {
			call, cancel := context.WithTimeout(ctx, a.cfg.HungAfter)
			_, err = now.body.GetStatus(call, &bodyv1.GetStatusRequest{})
			cancel()
		}
		// A core that ended as its conversation was closed says nothing of the next one.
		if now != nil && (a.now.Load() != now || now.leaving.Load()) {
			err = nil
		}
		// A core of another release answers, so it is not hung: a task says what it does not serve.
		if err == nil || status.Code(err) == codes.Unimplemented {
			if err != nil && !unknown {
				unknown = true
				a.cfg.Log.Error("the body's core is of another release", "error", explain(err, "GetStatus"))
			}
			limit, answered = a.cfg.HungAfter, time.Now()
		} else if ctx.Err() == nil && time.Since(answered) >= limit {
			a.once.Do(func() {
				a.cfg.Log.Error("the body's core does not answer", "for", limit, "error", err)
				close(a.hung)
				if a.cfg.Hung != nil {
					a.cfg.Hung()
				}
			})

			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(a.cfg.StatusEvery):
		}
	}
}

// Info answers INFO-1. The body serves no service of a session, and ends what a task left.
func (a *Adapter) Info() v1alpha1.Info {
	return v1alpha1.Info{Harness: harnessName, Version: a.cfg.Version, SpecRelease: v1alpha1.SpecRelease, SeesLeft: true}
}

// Check refuses a session that asks for what a body has not (ADR 0153 decision 3).
func (a *Adapter) Check(spec v1alpha1.SessionSpec) error {
	switch {
	case spec.Confined:
		return errors.New("confined: a body has no confined session")
	case spec.Model.UserLogin:
		return errors.New("model.userLogin: a body's brain has no login to use")
	}
	if err := spec.Home.CheckConfig(harnessName); err != nil {
		return err
	}
	_, err := a.spec(spec)

	return err
}

// Start begins a session. The body is configured by the session's first task.
func (a *Adapter) Start(spec v1alpha1.SessionSpec) (agentserver.Session, error) {
	configured, err := a.spec(spec)
	if err != nil {
		return nil, err
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(configured)
	if err != nil {
		return nil, fmt.Errorf("encode the body's spec: %w", err)
	}

	return &session{adapter: a, home: spec.Home != nil, id: rand.Text(), spec: raw}, nil
}

// ReadSpec reads a body's spec in protobuf's JSON form, which has to name a brain: a part that
// remembers.
func ReadSpec(text string) (*bodyv1.Spec, error) {
	spec := &bodyv1.Spec{}
	if err := protojson.Unmarshal([]byte(text), spec); err != nil {
		return nil, fmt.Errorf("the body's spec: %w", err)
	}
	for _, plugin := range spec.GetPlugins() {
		if plugin.GetRemembers() {
			return spec, nil
		}
	}

	return nil, errors.New("the body's spec has no brain")
}

// spec is the place's spec with the session's instructions and model in each brain.
func (a *Adapter) spec(spec v1alpha1.SessionSpec) (*bodyv1.Spec, error) {
	body := proto.CloneOf(a.cfg.Spec)
	for _, plugin := range body.GetPlugins() {
		if !plugin.GetRemembers() {
			continue
		}
		if plugin.Settings == nil {
			plugin.Settings = &structpb.Struct{}
		}
		settings := plugin.Settings
		if settings.Fields == nil {
			settings.Fields = map[string]*structpb.Value{}
		}
		if text := instructions(spec); text != "" {
			settings.Fields["instructions"] = structpb.NewStringValue(text)
		}
		if spec.Model.Name == "" {
			continue
		}
		// The brain calls its first model.
		models := settings.Fields["models"].GetListValue().GetValues()
		at := -1
		for i, model := range models {
			if model.GetStructValue().GetFields()["name"].GetStringValue() == spec.Model.Name {
				at = i
			}
		}
		if at < 0 {
			return nil, fmt.Errorf("model.name: %q is not one of the body's models", spec.Model.Name)
		}
		list := settings.Fields["models"].GetListValue()
		chosen := list.Values[at]
		list.Values = slices.Insert(slices.Delete(list.Values, at, at+1), 0, chosen)
	}
	return body, nil
}

// instructions are the session's standing instructions: who the bot is, then how it works.
func instructions(spec v1alpha1.SessionSpec) string {
	var parts []string
	if home := spec.Home; home != nil {
		parts = append(parts, home.Soul, home.Instructions)
	}
	parts = append(parts, spec.Instructions)

	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "\n\n")
}
