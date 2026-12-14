package file_test

import (
	"crypto/rand"
	"crypto/rsa"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/connector/internal/declaration"
	"github.com/garamsh/garam/connector/internal/defaultcluster"
	"github.com/garamsh/garam/connector/internal/defaultcluster/file"
	"github.com/garamsh/garam/connector/internal/identity"
	identityfile "github.com/garamsh/garam/connector/internal/identity/file"
	"github.com/garamsh/garam/lib/errorx"
)

func open(t *testing.T, dir string) *file.Store {
	t.Helper()
	files, err := identityfile.Open(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = files.Close() })
	return file.New(files)
}

func tempDir(t *testing.T) string {
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o700))
	return dir
}

func TestStore_KeepsEachInstancesKeyRecordCursorAndOutcomes(t *testing.T) {
	dir := tempDir(t)
	store := open(t, dir)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	want := defaultcluster.State{ListCursor: "grn:a/iam/instance/1",
		Withdrawn: map[string]bool{"grn:c/iam/instance/3": true},
		Held: map[string]*defaultcluster.Held{
			"grn:a/iam/instance/1": {Org: "grn:a", Cursor: "c7",
				Identity: identity.State{Binding: &identity.Binding{
					Record: identity.Record{GRN: "grn:a/iam/instance/1",
						ClientID: "client", TokenURL: "https://garam.test/token"},
					Key: key, KeySince: since}},
				Outcomes: map[string]declaration.Outcome{"bot": {Generation: 4,
					Result: declaration.NamespaceNotWatched, Message: "why"},
					"second": {Generation: 1, Result: declaration.Refused, Message: "past the cap",
						Reason: declaration.ReasonConcurrentBotCap}}},
			"grn:b/iam/instance/2": {Org: "grn:b",
				Outcomes: map[string]declaration.Outcome{}},
		}}

	require.NoError(t, store.Save(t.Context(), want))

	loaded, err := store.Load(t.Context())

	require.NoError(t, err)
	assert.Equal(t, want.ListCursor, loaded.ListCursor)
	assert.Equal(t, want.Withdrawn, loaded.Withdrawn)
	require.Len(t, loaded.Held, 2)
	held := loaded.Held["grn:a/iam/instance/1"]
	assert.Equal(t, "c7", held.Cursor)
	assert.Equal(t, "grn:a", held.Org)
	assert.Equal(t, want.Held["grn:a/iam/instance/1"].Outcomes, held.Outcomes)
	assert.True(t, key.Equal(held.Identity.Binding.Key))
	assert.Equal(t, since, held.Identity.Binding.KeySince)
	assert.Nil(t, loaded.Held["grn:b/iam/instance/2"].Identity.Binding)
}

func TestStore_WritesTheFileForItsAccountAlone(t *testing.T) {
	dir := tempDir(t)

	require.NoError(t, open(t, dir).Save(t.Context(), defaultcluster.State{}))

	info, err := os.Stat(filepath.Join(dir, "default-cluster.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestStore_RefusesAFileAnotherAccountMayRead(t *testing.T) {
	dir := tempDir(t)
	store := open(t, dir)
	require.NoError(t, store.Save(t.Context(), defaultcluster.State{}))
	require.NoError(t, os.Chmod(filepath.Join(dir, "default-cluster.json"), 0o644))

	_, err := store.Load(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindFailedPrecondition), "%v", err)
}

func TestStore_RefusesAFileItCannotRead(t *testing.T) {
	dir := tempDir(t)
	store := open(t, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "default-cluster.json"),
		[]byte("not json"), 0o600))

	_, err := store.Load(t.Context())

	assert.True(t, errorx.IsKind(err, errorx.KindDataLoss), "%v", err)
}

func TestStore_LoadsNothingWhereNoFileWasKept(t *testing.T) {
	state, err := open(t, tempDir(t)).Load(t.Context())

	require.NoError(t, err)
	assert.Empty(t, state.Held)
}
