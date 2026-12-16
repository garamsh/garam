package v1alpha1_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

func TestSocketPath_IsThePersonsRuntimeFolderWhereTheEnvironmentNamesOne(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, "")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	assert.Equal(t, "/run/user/1000/garam-bot/api.sock", v1alpha1.SocketPath(), "a person's session names XDG_RUNTIME_DIR (T-2)")

	t.Setenv("XDG_RUNTIME_DIR", "run/user/1000")
	assert.Equal(t, v1alpha1.DefaultSocket, v1alpha1.SocketPath(), "a relative XDG_RUNTIME_DIR is no runtime folder")

	t.Setenv("XDG_RUNTIME_DIR", "")
	assert.Equal(t, v1alpha1.DefaultSocket, v1alpha1.SocketPath(), "a system service's environment names none")

	t.Setenv(v1alpha1.SocketEnv, "/tmp/elsewhere.sock")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	assert.Equal(t, "/tmp/elsewhere.sock", v1alpha1.SocketPath(), "the client's variable comes first")
}
