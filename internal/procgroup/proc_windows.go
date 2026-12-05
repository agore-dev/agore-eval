//go:build windows

// Package procgroup starts child processes in their own process group so that
// the whole tree can be terminated together. It is shared by the cli driver,
// the MCP gateway, and other packages that spawn agent or MCP processes.
package procgroup

import "os/exec"

// Configure is a no-op on Windows.
func Configure(cmd *exec.Cmd) {}

// Kill terminates the command.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
