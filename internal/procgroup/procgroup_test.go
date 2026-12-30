package procgroup

import (
	"os/exec"
	"testing"
)

func TestBufferBoundsAndReturnsFullLength(t *testing.T) {
	b := NewBuffer(5)
	if n, err := b.Write([]byte("abc")); err != nil || n != 3 {
		t.Fatalf("write1 = %d, %v", n, err)
	}
	if n, err := b.Write([]byte("defgh")); err != nil || n != 5 {
		t.Fatalf("write2 = %d, %v", n, err)
	}
	if n, err := b.Write([]byte("more")); err != nil || n != 4 {
		t.Fatalf("write3 = %d, %v", n, err)
	}
	if got := b.String(); got != "abcde" {
		t.Fatalf("buffer = %q, want capped abcde", got)
	}
	empty := NewBuffer(0)
	if n, err := empty.Write([]byte("x")); err != nil || n != 1 || empty.String() != "" {
		t.Fatalf("zero buffer write = %d, %v, %q", n, err, empty.String())
	}
}

func TestConfigureSetsCancelAndWaitDelay(t *testing.T) {
	cmd := exec.Command("sh", "-c", "true")
	Configure(cmd)
	if cmd.Cancel == nil {
		t.Fatal("Configure did not set cmd.Cancel")
	}
	if cmd.WaitDelay != waitDelay || cmd.WaitDelay <= 0 {
		t.Fatalf("WaitDelay = %s, want %s", cmd.WaitDelay, waitDelay)
	}
	if err := cmd.Cancel(); err == nil {
		t.Fatal("Cancel before Start should report an error")
	}
	Cleanup(cmd)
	Cleanup(nil)
	if err := Kill(nil); err == nil {
		t.Fatal("Kill(nil) should return an error")
	}
}
