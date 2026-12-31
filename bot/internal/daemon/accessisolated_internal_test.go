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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/workspacefake"
)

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
