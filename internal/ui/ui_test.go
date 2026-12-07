package ui

import (
	"testing"
)

func TestInitDisablesColorWhenNotTTY(t *testing.T) {
	// go test's stdout is not a terminal, so Init must leave it non-interactive (plain text).
	Init(false)
	if Interactive() {
		t.Fatal("expected non-interactive mode when stdout is not a TTY")
	}
	Init(true)
	if Interactive() {
		t.Fatal("expected non-interactive mode with --no-color")
	}
}

func TestStatusMarks(t *testing.T) {
	Init(true)
	cases := map[StatusKind]string{
		StatusSuccess: "✓",
		StatusFailure: "✗",
		StatusError:   "!",
		StatusSkipped: "-",
		StatusInfo:    "·",
	}
	for kind, want := range cases {
		if got := StatusMark(kind); got != want {
			t.Fatalf("StatusMark(%v) = %q, want %q", kind, got, want)
		}
	}
	if got := StatusLine(StatusSuccess, "ok"); got != "✓ ok" {
		t.Fatalf("StatusLine = %q", got)
	}
}

func TestJSONFallsBackToPlainInNonInteractive(t *testing.T) {
	// In non-interactive mode JSON output must be raw MarshalIndent text (consumed by CI).
	Init(true)
	got := JSON(map[string]any{"ok": true})
	want := "{\n  \"ok\": true\n}"
	if got != want {
		t.Fatalf("JSON = %q, want %q", got, want)
	}
}
