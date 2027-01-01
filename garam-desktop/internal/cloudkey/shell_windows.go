package cloudkey

import (
	"context"
	"os/exec"
	"time"
)

// shell is command as a person's shell runs it.
func shell(ctx context.Context, _, command string) *exec.Cmd {
	c := exec.CommandContext(ctx, "cmd", "/C", command) //nolint:gosec // the owner's own
	c.WaitDelay = time.Second
	return c
}
