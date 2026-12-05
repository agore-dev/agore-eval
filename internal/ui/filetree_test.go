package ui

import (
	"strings"
	"testing"
)

func TestFileTreeRender(t *testing.T) {
	Init(true)
	out := NewFileTree(".",
		"eval.yaml",
		"agent-builtin.yaml",
		"configs/model.yaml",
	).Render()
	for _, want := range []string{".", "eval.yaml", "agent-builtin.yaml", "configs", "model.yaml", "╰──", "├──"} {
		if !strings.Contains(out, want) {
			t.Fatalf("file tree missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Fatalf("plain file tree contains ANSI escapes: %q", out)
	}
}
