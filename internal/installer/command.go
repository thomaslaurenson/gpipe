package installer

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// command builds an exec.Cmd that is killed when ctx is cancelled. WaitDelay
// matters as much as the context: killing the child does not close a pipe a
// grandchild still holds, such as a version-manager shim's, and without it the
// cancelled run waits for that grandchild to finish on its own.
//
// The delay also starts when the child exits normally, so a child that exits
// but leaves its output open past it ends in exec.ErrWaitDelay. Callers tell
// that apart from a refusal with exitedNonZero.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = time.Second
	return c
}

// exitedNonZero reports whether err means the command ran to the end and
// exited with a non-zero status: its answer was no. Any other error means it
// gave no answer, such as a command that could not start, was killed by a
// signal, or exited leaving its output open past WaitDelay.
func exitedNonZero(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.Exited()
}
