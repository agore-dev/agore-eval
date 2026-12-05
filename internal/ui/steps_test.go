package ui

import (
	"strings"
	"testing"
)

func TestStepsRender(t *testing.T) {
	Init(true)
	out := NewSteps("next:", "agore-eval validate eval.yaml", "agore-eval eval eval.yaml").Render()
	want := "next:\n  → agore-eval validate eval.yaml\n  → agore-eval eval eval.yaml"
	if out != want {
		t.Fatalf("Steps = %q, want %q", out, want)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("plain steps contain ANSI escapes")
	}
}
