package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/procgroup"
)

// setupOutputLimit bounds captured setup output so a noisy command cannot grow
// harness memory without limit.
const setupOutputLimit = 4 << 20

// runCaseSetup runs the case setup commands in the workspace. The caller owns
// the case deadline: setup and the driver share one context. Each command runs
// in its own process group so a timeout also stops grandchildren.
func runCaseSetup(ctx context.Context, workspace string, commands []string, env map[string]string) error {
	for _, command := range commands {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = workspace
		cmd.Env = drivers.MergeEnv(os.Environ(), env)
		procgroup.Configure(cmd)
		out := newSetupBuffer(setupOutputLimit)
		cmd.Stdout = out
		cmd.Stderr = out
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("case setup %q: %w", command, err)
		}
		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = procgroup.Kill(cmd)
			case <-done:
			}
		}()
		err := cmd.Wait()
		close(done)
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("case setup %q: timed out", command)
		}
		if err != nil {
			return fmt.Errorf("case setup %q: %w: %s", command, err, truncateSetupOutput(strings.TrimSpace(out.String())))
		}
	}
	return nil
}

// setupBuffer keeps the first max bytes written to it and discards the rest.
type setupBuffer struct {
	buf bytes.Buffer
	max int
}

func newSetupBuffer(max int) *setupBuffer { return &setupBuffer{max: max} }

func (b *setupBuffer) Write(p []byte) (int, error) {
	if remaining := b.max - b.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *setupBuffer) String() string { return b.buf.String() }

func truncateSetupOutput(s string) string {
	const limit = 2000
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "...[truncated]"
}
