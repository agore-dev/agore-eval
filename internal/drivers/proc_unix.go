//go:build !windows

package drivers

import (
	"os/exec"

	"github.com/agore-dev/agore-eval/internal/procgroup"
)

// configureProcessGroup is kept as a thin wrapper so existing driver code and
// tests share one process-group implementation with internal/planes/mcpgateway.
func configureProcessGroup(cmd *exec.Cmd) {
	procgroup.Configure(cmd)
}

func killProcessGroup(cmd *exec.Cmd) error {
	return procgroup.Kill(cmd)
}
