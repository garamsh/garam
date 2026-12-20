package place

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"

	"github.com/garamsh/garam/lib/errorx"
)

// WorkspaceKind is where a bot's work runs: the name of the provider
// of interface 3 that makes its workspace (ADR-0220 decision 2).
type WorkspaceKind string

// The kinds a bot's work runs in.
const (
	// KindHostSandbox is the host, in an OS sandbox: the default.
	KindHostSandbox WorkspaceKind = standardProvider
)

// Kinds are the kinds, the default first.
var Kinds = []WorkspaceKind{KindHostSandbox}

// ErrNoKind is a kind that is none of Kinds.
var ErrNoKind = errorx.NewWithCode(errorx.KindInvalidArgument, "workspace.kind_unknown", "that is not a kind of workspace", nil)

// ErrKindNotReady is a kind whose provider the place does not hold, or
// holds and cannot run.
var ErrKindNotReady = errorx.NewWithCode(errorx.KindFailedPrecondition, "workspace.kind_not_ready", "this PC cannot run that kind of workspace", nil)

// Valid reports whether k is one of Kinds.
func (k WorkspaceKind) Valid() bool { return slices.Contains(Kinds, k) }

// Class is the WorkspaceClass a bot of kind k works in: the standard
// one on the host sandbox.
func (k WorkspaceKind) Class() string {
	return StandardClass
}

// Runtime is how a form names the kind.
func (k WorkspaceKind) Runtime() string {
	return RuntimeHostSandbox
}

// KindOfClass is the kind of the class a bot works in, and "" for a
// class the app did not make.
func KindOfClass(class string) WorkspaceKind {
	for _, k := range Kinds {
		if k.Class() == class {
			return k
		}
	}
	return ""
}

// NotLinkedMessage is a kind's message where the daemon links no
// provider of it.
const NotLinkedMessage = "this PC's daemon does not link it"

// KindStatus says whether this PC can run a kind of workspace.
type KindStatus struct {
	Kind  WorkspaceKind `json:"kind"`
	Ready bool          `json:"ready"`
	// Message says what the PC lacks where it is not ready.
	Message string `json:"message"`
}

// KindStatuses reads the place and answers each of Kinds, in order. A
// provider the place does not list is not ready.
func (c *Client) KindStatuses(ctx context.Context) ([]KindStatus, error) {
	if err := c.Check(ctx); err != nil {
		return nil, err
	}
	path := v1alpha1.Prefix + "/place"
	a, err := send(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if a.status != http.StatusOK {
		return nil, a.failure(http.MethodGet, path)
	}
	var held v1alpha1.Place
	if err := json.Unmarshal(a.body, &held); err != nil {
		return nil, fmt.Errorf("read the place: %w", err)
	}
	all := make([]KindStatus, 0, len(Kinds))
	for _, k := range Kinds {
		status := KindStatus{Kind: k, Message: NotLinkedMessage}
		for _, p := range held.Providers {
			if p.Name == string(k) {
				status.Ready, status.Message = p.Ready, p.Message
				if !p.Ready && p.Message == "" {
					status.Message = "it is not ready"
				}
			}
		}
		if status.Ready {
			status.Message = ""
		}
		all = append(all, status)
	}
	return all, nil
}

// SetKind has the Bot name work in a workspace of kind, after its
// current task as UpdateBot's, keeping the lifetime of its files. A Bot
// that already works in that kind is left alone and is not restarted;
// a kind the place cannot run is ErrKindNotReady and nothing is
// changed.
func (c *Client) SetKind(ctx context.Context, name string, kind WorkspaceKind) error {
	if !kind.Valid() {
		return errorx.Wrap(ErrNoKind, string(kind))
	}
	statuses, err := c.KindStatuses(ctx)
	if err != nil {
		return err
	}
	for _, s := range statuses {
		if s.Kind == kind && !s.Ready {
			return errorx.Wrap(ErrKindNotReady, fmt.Sprintf("%s: %s", kind, s.Message))
		}
	}
	return c.editUnless(ctx, name, func() error { return c.ensureClass(ctx, kind.Class()) },
		func(bot Described) bool { return bot.Settings.Environment.Size == kind.Class() },
		func(spec *declared.BotSpec) { moveHome(spec, kind.Class()) })
}

// moveHome has the home workspace of spec be made in class, adding it
// where spec has none.
func moveHome(spec *declared.BotSpec, class string) {
	for i, w := range spec.Workspaces {
		if w.Name == homeWorkspace && w.Template != nil {
			spec.Workspaces[i].Template.Class = class
			return
		}
	}
	spec.Workspaces = append(spec.Workspaces, declared.WorkspaceAttachment{
		Name: homeWorkspace, Template: &declared.WorkspaceTemplate{Class: class, Lifetime: declared.LifetimeBot},
	})
}

// ThroughGateway reports whether the bot name's requests go through a
// gateway that puts its secrets in: a bot of the host sandbox, whose
// proxy sends them to the PC's egress gateway (bot ADR 0096). A bot
// whose class the app did not make sends them straight out.
func (c *Client) ThroughGateway(ctx context.Context, name string) (bool, error) {
	bot, err := c.Describe(ctx, name)
	if err != nil {
		return false, err
	}
	return KindOfClass(bot.Settings.Environment.Size) == KindHostSandbox, nil
}
