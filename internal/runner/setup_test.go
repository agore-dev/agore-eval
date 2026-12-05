//go:build !windows

package runner

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunCaseSetupHonorsDeadline(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := runCaseSetup(ctx, dir, []string{"sleep 5"}, nil)
	if err == nil {
		t.Fatal("setup should fail when the case deadline expires")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("setup took %s, want about 200ms", elapsed)
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("error = %v, want a timeout", err)
	}
}

func TestRunCaseSetupKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	// The shell writes its background child's pid and waits. A group kill must
	// also end that grandchild, not just the shell.
	err := runCaseSetup(ctx, dir, []string{"sleep 30 & echo $! > child.pid; wait"}, nil)
	if err == nil {
		t.Fatal("setup should time out")
	}
	raw, readErr := os.ReadFile(filepath.Join(dir, "child.pid"))
	if readErr != nil {
		t.Fatalf("read child.pid: %v", readErr)
	}
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if parseErr != nil {
		t.Fatalf("parse child.pid %q: %v", raw, parseErr)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if killErr := syscall.Kill(pid, 0); killErr == syscall.ESRCH {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("setup grandchild %d is still running after timeout", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSetupBufferCapsOutput(t *testing.T) {
	buf := newSetupBuffer(setupOutputLimit)
	chunk := make([]byte, 1<<20)
	for i := 0; i < 5; i++ {
		if _, err := buf.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(buf.String()); got != setupOutputLimit {
		t.Fatalf("captured %d bytes, want %d", got, setupOutputLimit)
	}
}
