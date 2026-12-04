package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// Runner returns stdout and exit code; a non-zero exit is data, not an error.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, int, error)

// waitDelay keeps a D-state child (suspended pool, hung HBA) from wedging the poller.
const waitDelay = 2 * time.Second

func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = waitDelay
	out, err := cmd.Output()
	if err == nil {
		return out, 0, nil
	}
	if ctx.Err() != nil {
		return out, -1, ctx.Err()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.Exited() {
		return out, ee.ExitCode(), nil
	}
	return out, -1, err
}
