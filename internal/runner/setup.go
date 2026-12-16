package runner

import (
	"context"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"os"
	"os/exec"
	"strings"
)

const setupOutputLimit = 4 << 20

func runCaseSetup(ctx context.Context, workspace string, commands []string, env map[string]string) error {
	for _, command := range commands {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = workspace
		cmd.Env = config.MergeEnv(os.Environ(), env)
		procgroup.Configure(cmd)
		out := procgroup.NewBuffer(setupOutputLimit)
		cmd.Stdout = out
		cmd.Stderr = out
		if err := cmd.Start(); err != nil { return fmt.Errorf("case setup %q: %w", command, err) }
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
		if errors.Is(ctx.Err(), context.DeadlineExceeded) { return fmt.Errorf("case setup %q: timed out", command) }
		if errors.Is(ctx.Err(), context.Canceled) { return fmt.Errorf("case setup %q: canceled", command) }
		if err != nil { return fmt.Errorf("case setup %q: %w: %s", command, err, truncateSetupOutput(strings.TrimSpace(out.String()))) }
	}
	return nil
}
func truncateSetupOutput(s string) string {
	const limit = 2000
	if len(s) <= limit { return s }
	return s[:limit] + "...[truncated]"
}
