package ui

import (
	"strings"
	"testing"
)

func TestTableRendersSharedStyle(t *testing.T) {
	Init(true)
	out := NewTable("NAME", "COUNT").
		Right(1).
		Row("alpha", "1").
		Footer("TOTAL", "1").
		Render()
	if strings.Contains(out, "\x1b") {
		t.Fatalf("plain table contains ANSI escapes: %q", out)
	}
	for _, want := range []string{"NAME", "COUNT", "alpha", "TOTAL", "─"} {
		if !strings.Contains(out, want) {
			t.Fatalf("table missing %q:\n%s", want, out)
		}
	}
}
