package daemon

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

// A daemon that ended between the move of a folder and the renaming of those that share it finds no
// workspace under the old name, and the next acquire finishes the move all the same.
func TestAcquire_FinishesAMoveWhoseFolderIsAlreadyUnderTheNewName(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	place := &onePlace{key: key, uid: "first"}
	caps := workspace.Capabilities{Labels: true, SharedHome: true}
	public := &takingProvider{Provider: workspacefake.New(caps)}
	isolated := &takingProvider{Provider: workspacefake.New(caps)}
	image := "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	server, err := NewAccessServer(AccessOptions{
		Places: place, Origin: testOrigin, Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		Workspaces: []WorkspaceProvider{{Name: "container", Provider: public, Isolated: isolated, Images: map[string]string{"claude-code": image}}},
	})
	require.NoError(t, err)

	send(t, server.(*accessServer), place, key, http.MethodPut, access.WorkspacesPath+"main")

	was := workspaceName("pc", "ada", "first", "main", false)
	assert.Equal(t, []workspace.Name{was, workspaceName("pc", "ada", "first", "main", true)}, isolated.taken)
}

// takingProvider is workspacefake that records what it is asked to take, and answers it with err. With
// moves it moves the workspace as hostworkspace.Provider.Take moves a folder.
type takingProvider struct {
	*workspacefake.Provider
	err   error
	moves bool
	taken []workspace.Name
}

func (p *takingProvider) Take(ctx context.Context, from workspace.Provider, was, name workspace.Name) (bool, error) {
	p.taken = append(p.taken, was, name)
	if !p.moves || p.err != nil {
		return false, p.err
	}
	held, err := from.Get(ctx, was)
	if errors.Is(err, workspace.ErrNotFound) {
		return false, nil // as hostworkspace's Take of a folder that is gone
	}
	if err != nil {
		return false, err
	}
	held.Spec.Egress = nil // what the next Create replaces; this provider takes no rule
	if _, _, err := p.Create(ctx, name, held.Spec); err != nil {
		return false, err
	}

	return false, from.Delete(ctx, was)
}

func TestAcquire_TakesTheFolderOfTheOtherNameAndDeletesNone_ADR0451(t *testing.T) {
	for _, c := range []struct {
		name  string
		fails error
	}{{"moved", nil}, {"that cannot be moved", errors.New("no room")}} {
		t.Run(c.name, func(t *testing.T) {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			require.NoError(t, err)
			place := &onePlace{key: key, uid: "first"}
			caps := workspace.Capabilities{Labels: true}
			log := &bytes.Buffer{}
			public := &takingProvider{Provider: workspacefake.New(caps)}
			isolated := &takingProvider{Provider: workspacefake.New(caps), err: c.fails}
			server, err := NewAccessServer(AccessOptions{
				Places: place, Origin: testOrigin, Logger: slog.New(slog.NewTextHandler(log, nil)),
				Workspaces: []WorkspaceProvider{{Name: "container", Provider: public, Isolated: isolated, Images: map[string]string{
					"claude-code": "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000",
				}}},
			})
			require.NoError(t, err)
			s := server.(*accessServer)
			// The workspace the Bot had before the daemon linked a provider with no network.
			was := workspaceName("pc", "ada", "first", "main", false)
			name := workspaceName("pc", "ada", "first", "main", true)
			place.uid = "first"
			_, _, err = public.Create(t.Context(), was, workspace.Spec{Image: "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000", Resources: workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}})
			require.NoError(t, err)

			answer := send(t, s, place, key, http.MethodPut, access.WorkspacesPath+"main")

			assert.Equal(t, []workspace.Name{was, name}, isolated.taken)
			_, err = public.Get(t.Context(), was)
			assert.NoError(t, err, "nothing is deleted")
			_, err = isolated.Get(t.Context(), name)
			if c.fails == nil {
				assert.NoError(t, err, "the bot goes on to its workspace")
				return
			}
			assert.Contains(t, answer.Body.String(), c.fails.Error(), "it says why")
			assert.ErrorIs(t, err, workspace.ErrNotFound, "no empty folder is made in its place")
		})
	}
}

// What shares a folder is stopped before the folder moves, and the folder stays where it cannot be.
func TestAcquire_StopsWhatSharesTheFolderBeforeItIsTaken(t *testing.T) {
	for _, c := range []struct {
		name  string
		stops bool
	}{{"stopped", true}, {"that cannot be stopped", false}} {
		t.Run(c.name, func(t *testing.T) {
			key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			require.NoError(t, err)
			place := &onePlace{key: key, uid: "first"}
			caps := workspace.Capabilities{Labels: true, SharedHome: true}
			public := &takingProvider{Provider: workspacefake.New(caps)}
			isolated := &takingProvider{Provider: workspacefake.New(caps)}
			var old workspace.Provider = public
			if !c.stops {
				old = unstoppable{public}
			}
			image := "registry.example/claude-code@sha256:0000000000000000000000000000000000000000000000000000000000000000"
			server, err := NewAccessServer(AccessOptions{
				Places: place, Origin: testOrigin, Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
				Workspaces: []WorkspaceProvider{{Name: "container", Provider: old, Isolated: isolated, Images: map[string]string{"claude-code": image}}},
			})
			require.NoError(t, err)
			was := workspaceName("pc", "ada", "first", "main", false)
			resources := workspace.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}
			_, _, err = public.Create(t.Context(), was, workspace.Spec{Image: image, Resources: resources})
			require.NoError(t, err)
			_, _, err = public.Create(t.Context(), "chat", workspace.Spec{Image: image, Resources: resources, HomeOf: was})
			require.NoError(t, err)

			send(t, server.(*accessServer), place, key, http.MethodPut, access.WorkspacesPath+"main")

			if !c.stops {
				assert.Empty(t, isolated.taken)
				return
			}
			sharer, err := public.Get(t.Context(), "chat")
			require.NoError(t, err)
			assert.Equal(t, workspace.PhaseStopped, sharer.Status.Phase)
			assert.NotEmpty(t, isolated.taken)
		})
	}
}

// unstoppable is a provider none of whose workspaces can be stopped.
type unstoppable struct{ *takingProvider }

func (unstoppable) Stop(context.Context, workspace.Name, time.Duration) (workspace.Workspace, error) {
	return workspace.Workspace{}, errors.New("it runs on")
}
