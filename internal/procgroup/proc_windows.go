//go:build windows

package procgroup

import (
	"os"
	"os/exec"
	"time"
)

const waitDelay = 2 * time.Second

func Configure(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return Kill(cmd) }
	cmd.WaitDelay = waitDelay
}

func Kill(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return os.ErrProcessDone
	}
	return cmd.Process.Kill()
}

// Cleanup has no portable process-group equivalent on Windows.
func Cleanup(cmd *exec.Cmd) {}
