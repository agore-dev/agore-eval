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

	"github.com/agore-dev/agore-eval/internal/procgroup"
)

func TestRunCaseSetupHonorsDeadlineAndCancel(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := runCaseSetup(ctx, dir, []string{"sleep 5"}, nil)
	if err == nil || time.Since(start) > 2*time.Second || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v elapsed=%s", err, time.Since(start))
	}
	cctx, ccancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		ccancel()
	}()
	err = runCaseSetup(cctx, dir, []string{"sleep 5"}, nil)
	if err == nil || !strings.Contains(err.Error(), "canceled") || strings.Contains(err.Error(), "timed out") {
		t.Fatalf("cancel err = %v", err)
	}
}

func TestRunCaseSetupKillsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	err := runCaseSetup(ctx, dir, []string{"sleep 30 & echo $! > child.pid; wait"}, nil)
	if err == nil {
		t.Fatal("setup should time out")
	}
	raw, readErr := os.ReadFile(filepath.Join(dir, "child.pid"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	deadline := time.Now().Add(2 * time.Second)
	for {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("grandchild %d still running", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestProcGroupBufferCapsOutput(t *testing.T) {
	buf := procgroup.NewBuffer(setupOutputLimit)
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
