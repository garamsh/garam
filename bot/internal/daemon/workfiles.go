package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// ErrNotWorker is a Bot that does not work for one the place holds, whose files are carried nowhere.
var ErrNotWorker = fmt.Errorf("%w: the bot works for no bot as a worker", ErrInvalidRequest)

// workProvider is a workspace provider that carries files between two homes of this PC
// (hostworkspace.Provider is one).
type workProvider interface {
	workspace.Provider
	CloneRepository(ctx context.Context, from workspace.Provider, source, worker workspace.Name, c hostworkspace.Clone) (hostworkspace.Cloned, error)
	BringBack(ctx context.Context, from workspace.Provider, source, worker workspace.Name, b hostworkspace.Bring) (hostworkspace.Brought, error)
	Unsaved(ctx context.Context, worker workspace.Name) (guest.UnsavedAnswer, hostworkspace.Generation, error)
	DeleteChecked(ctx context.Context, worker workspace.Name, checked hostworkspace.Generation) error
}

// WorkFiles carries files between a worker and the Bot it works for (bot ADR 0158). Every method
// takes the worker's name alone: the other side is always the Bot that it works for.
type WorkFiles interface {
	Clone(ctx context.Context, worker string, r v1alpha1.CloneRequest) (v1alpha1.CloneAnswer, error)
	Take(ctx context.Context, worker string, r v1alpha1.TakeRequest) (v1alpha1.TakeAnswer, error)
	Unsaved(ctx context.Context, worker string) (v1alpha1.Unsaved, error)
	Remove(ctx context.Context, worker string, r v1alpha1.CheckedRemoval) error
}

// NewWorkFiles is the workers' files of the Bots of svc, which providers hold.
func NewWorkFiles(svc Service, providers []WorkspaceProvider) WorkFiles {
	w := &workFiles{svc: svc, providers: map[string]WorkspaceProvider{}}
	for _, p := range providers {
		w.providers[p.Name] = p
	}
	return w
}

// WithWorkFiles has the handler serve the workers' files.
func WithWorkFiles(w WorkFiles) HandlerOption {
	return func(h *handler) { h.workFiles = w }
}

type workFiles struct {
	svc       Service
	providers map[string]WorkspaceProvider
}

// stopWorkerGrace is what a worker's workspace is given to end before its files are looked at.
const stopWorkerGrace = 15 * time.Second

// asRefusal gives the provider's errors the daemon's codes.
func asRefusal(err error) error {
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		return fmt.Errorf("%w: %w", ErrNoHome, err)
	case errors.Is(err, workspace.ErrInvalid):
		return fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	return err
}

// home is one Bot's home and the provider that holds it.
type home struct {
	provider workProvider
	name     workspace.Name
	uid      string
}

func (w *workFiles) homeOf(bot string) (home, error) {
	info, err := w.svc.DeclaredBot(bot)
	if err != nil {
		return home{}, err
	}
	providerName, name, err := homeNameOf(w.svc, bot, info, false)
	if err != nil {
		return home{}, err
	}
	p, ok := w.providers[providerName]
	if !ok {
		return home{}, fmt.Errorf("%w: the daemon runs no %q provider", ErrNoHome, providerName)
	}
	held := p.Provider
	// A Bot with no network of its own has its home at the provider that has none.
	if p.Isolated != nil {
		if _, name, err = homeNameOf(w.svc, bot, info, true); err != nil {
			return home{}, err
		}
		held = routed{public: p.Provider, isolated: p.Isolated}.of(name)
	}
	carries, ok := held.(workProvider)
	if !ok {
		return home{}, fmt.Errorf("%w: the %q provider carries no files", ErrNoHome, providerName)
	}

	return home{provider: carries, name: name, uid: info.UID}, nil
}

// pair is the homes of the worker and of the Bot it works for.
func (w *workFiles) pair(worker string) (side, lead home, err error) {
	of, ok := w.svc.LeadOf(worker)
	if !ok {
		return side, lead, ErrNotWorker
	}
	if side, err = w.homeOf(worker); err != nil {
		return side, lead, err
	}
	lead, err = w.homeOf(of)

	return side, lead, err
}

// Clone implements WorkFiles.
func (w *workFiles) Clone(ctx context.Context, worker string, r v1alpha1.CloneRequest) (v1alpha1.CloneAnswer, error) {
	side, lead, err := w.pair(worker)
	if err != nil {
		return v1alpha1.CloneAnswer{}, err
	}
	made, err := side.provider.CloneRepository(ctx, lead.provider, lead.name, side.name, hostworkspace.Clone{
		Folder: r.Folder, Branch: r.Branch, Name: r.Name,
		// A worker that has not run has no workspace yet, which the provider records by these.
		Labels: map[string]string{hostworkspace.LabelBotName: worker, hostworkspace.LabelBotUID: side.uid},
	})

	return v1alpha1.CloneAnswer{Base: made.Base}, asRefusal(err)
}

// Take implements WorkFiles.
func (w *workFiles) Take(ctx context.Context, worker string, r v1alpha1.TakeRequest) (v1alpha1.TakeAnswer, error) {
	side, lead, err := w.pair(worker)
	if err != nil {
		return v1alpha1.TakeAnswer{}, err
	}
	got, err := side.provider.BringBack(ctx, lead.provider, lead.name, side.name, hostworkspace.Bring{
		Clone: r.Clone, Branch: r.Branch, Files: r.Files, As: r.As,
	})

	return v1alpha1.TakeAnswer{Base: got.Base, Commit: got.Commit}, asRefusal(err)
}

// still is the home of a stopped worker, which begins no task until release is called.
func (w *workFiles) still(ctx context.Context, worker string) (side home, release func(), err error) {
	if _, ok := w.svc.LeadOf(worker); !ok {
		return side, nil, ErrNotWorker
	}
	entry, err := w.svc.Object(v1alpha1.KindBot, worker)
	if err != nil {
		return side, nil, err
	}
	if !entry.Stopped {
		return side, nil, fmt.Errorf("%w: it has not stopped", ErrBotBusy)
	}
	if side, err = w.homeOf(worker); err != nil {
		return side, nil, err
	}
	release = w.svc.HoldTasks(worker)
	if _, err := side.provider.Stop(ctx, side.name, stopWorkerGrace); err != nil && !errors.Is(err, workspace.ErrNotFound) {
		release()
		return side, nil, fmt.Errorf("stop a worker's workspace: %w", err)
	}

	return side, release, nil
}

// Unsaved implements WorkFiles.
func (w *workFiles) Unsaved(ctx context.Context, worker string) (v1alpha1.Unsaved, error) {
	side, release, err := w.still(ctx, worker)
	if err != nil {
		return v1alpha1.Unsaved{}, err
	}
	defer release()
	got, checked, err := side.provider.Unsaved(ctx, side.name)
	if err != nil {
		return v1alpha1.Unsaved{}, asRefusal(err)
	}
	u := v1alpha1.Unsaved{
		Proved: got.Proved, Files: got.Files, More: got.More, Unreadable: got.Unreadable, Bytes: got.Bytes,
		Checked: string(checked),
	}
	for _, r := range got.Repositories {
		u.Repositories = append(u.Repositories, v1alpha1.UnsavedRepository{Path: r.Path, Reasons: r.Reasons, Unreadable: r.Unreadable})
	}

	return u, nil
}

// Remove implements WorkFiles. The removal goes on though the client ends the request.
func (w *workFiles) Remove(ctx context.Context, worker string, r v1alpha1.CheckedRemoval) error {
	if r.Checked == "" {
		return fmt.Errorf("%w: a removal names the check it follows", ErrInvalidRequest)
	}
	ctx = context.WithoutCancel(ctx)
	side, release, err := w.still(ctx, worker)
	if err != nil {
		return err
	}
	defer release()

	return asRefusal(side.provider.DeleteChecked(ctx, side.name, hostworkspace.Generation(r.Checked)))
}

// serveWorkFiles decodes a request of the workers' files and answers what serve did.
func serveWorkFiles[Q, A any](h *handler, serve func(WorkFiles, context.Context, string, Q) (A, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q Q
		if h.workFiles == nil {
			h.fail(w, r, fmt.Errorf("%w: the daemon holds no workspace", ErrNoHome))
			return
		}
		if err := decode(r, &q); err != nil {
			h.fail(w, r, err)
			return
		}
		a, err := serve(h.workFiles, r.Context(), r.PathValue("name"), q)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		answer(w, http.StatusOK, a)
	}
}

func (h *handler) unsaved(w http.ResponseWriter, r *http.Request) {
	if h.workFiles == nil {
		h.fail(w, r, fmt.Errorf("%w: the daemon holds no workspace", ErrNoHome))
		return
	}
	u, err := h.workFiles.Unsaved(r.Context(), r.PathValue("name"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	answer(w, http.StatusOK, u)
}

func (h *handler) removeChecked(w http.ResponseWriter, r *http.Request) {
	var q v1alpha1.CheckedRemoval
	if h.workFiles == nil {
		h.fail(w, r, fmt.Errorf("%w: the daemon holds no workspace", ErrNoHome))
		return
	}
	err := decode(r, &q)
	if err == nil {
		err = h.workFiles.Remove(r.Context(), r.PathValue("name"), q)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
