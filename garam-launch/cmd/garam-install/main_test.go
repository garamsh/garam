package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-launch/internal/install"
)

func TestRun(t *testing.T) {
	i := install.New(install.Places{}, func(_ context.Context, program string, _ ...string) ([]byte, error) {
		if program == "/usr/bin/pacman" {
			return []byte("garam\n"), nil
		}
		return nil, errors.New("not installed")
	}, time.Now)
	var out bytes.Buffer
	require.NoError(t, run(t.Context(), i, []string{"format"}, 1000, strings.NewReader(""), &out))
	assert.Equal(t, "arch\n", out.String())
	for _, args := range [][]string{nil, {"install"}, {"install", "/tmp/garam.deb"}, {"other"}} {
		require.Error(t, run(t.Context(), i, args, 1000, strings.NewReader(""), &out))
	}
}
