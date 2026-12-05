package ui

import (
	"strings"
	"testing"
)

func TestPropertiesRender(t *testing.T) {
	Init(true)
	out := NewProperties().
		Row("benchmark", "first").
		RightValues().
		Render()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("plain properties contain ANSI escapes: %q", out)
	}
	for _, want := range []string{"PROPERTY", "VALUE", "benchmark", "first"} {
		if !strings.Contains(out, want) {
			t.Fatalf("properties missing %q:\n%s", want, out)
		}
	}
}
