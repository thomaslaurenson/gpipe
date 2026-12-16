package installer

import (
	"context"
	"os/exec"
	"time"
)

// command builds an exec.Cmd that is killed when ctx is cancelled. WaitDelay
// matters as much as the context: killing the child does not close a pipe a
// grandchild still holds, such as a version-manager shim's, and without it the
// cancelled run waits for that grandchild to finish on its own.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = time.Second
	return c
}
