//go:build !windows

// Package procgroup starts child processes in their own process group so that
// the whole tree can be terminated together. It is shared by the cli driver,
// the MCP gateway, and other packages that spawn agent or MCP processes.
package procgroup

import (
	"os/exec"
	"syscall"
)

// Configure puts the command in a new process group.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Kill terminates the command's whole process group.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
