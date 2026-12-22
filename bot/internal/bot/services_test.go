package bot_test

import (
	"context"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// A Bot that names codehub reaches it through the egress gateway, so the workspace is written no token
// file for it (interface 2's CRED-1, SVC-1), and a place that answers no route for it is reported in the
// status as not reaching it (bot ADR 0108).
func TestWorkspace_WritesNoTokenFileForADeclaredService(t *testing.T) {
	c := &trustingConnector{}
	server := httptest.NewTLSServer(c)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	trustFile, credentialFile := filepath.Join(dir, "ca.crt"), filepath.Join(dir, "credential")
	require.NoError(t, os.WriteFile(trustFile,
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600))
	require.NoError(t, os.WriteFile(credentialFile, []byte("credential"), 0o600))
	key, err := bot.NewKey()
	require.NoError(t, err)
	declared := v1alpha1.ServicePermission{Name: "codehub", Server: "https://codehub.place.test", Audience: "codehub"}
	waits := &sleeps{}
	w, err := bot.NewWorkspace(bot.WorkspaceConfig{
		URL: server.URL, TrustFile: trustFile, CredentialFile: credentialFile, Attachment: attachment, Key: key,
		Sleep: waits.sleep, Services: []v1alpha1.ServicePermission{declared},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx, func(error) {})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	writtenAt(t, w)
	require.Eventually(t, func() bool { return len(waits.recorded()) > 0 }, 5*time.Second, time.Millisecond)

	var paths []string
	for _, files := range c.recorded() {
		for _, f := range files {
			paths = append(paths, f.Path)
			assert.False(t, strings.Contains(f.Path, "services"), "a service's file was written: %s", f.Path)
		}
	}
	assert.Contains(t, paths, bot.ModelKeyPath, "control: the session's own files are written")
	assert.Equal(t, []v1alpha1.ServicePermission{declared}, w.Services(), "the declared service is presented to the session")
	assert.Equal(t, []string{"codehub"}, w.Status().ServicesUnavailable, "a service the place answers no placeholder for is reported")
}
