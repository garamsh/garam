//go:build darwin && cgo

package localauth_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/remote"
	"github.com/garamsh/garam/garam-desktop/internal/remote/localauth"
)

// macOS is asked for real and nobody answers: the step ends with its
// context, confirmed by nothing, whether or not a window showed.
func TestNew_AQuestionNobodyAnswersConfirmsNothingAndEnds(t *testing.T) {
	c := localauth.New(func(context.Context) string { return "en" })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	ran := make(chan error, 1)

	go func() { ran <- c.Confirm(ctx, remote.Act{Kind: remote.ActTurnOn}) }()

	select {
	case err := <-ran:
		assert.Error(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the question outlived its step")
	}
}
