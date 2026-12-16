package ui

import (
	"strings"
	"testing"
)

func TestInitDisablesColorWhenNotTTY(t *testing.T) {
	Init(false)
	if Interactive() {
		t.Fatal("expected non-interactive when stdout is not a TTY")
	}
	Init(true)
	if Interactive() {
		t.Fatal("expected non-interactive with --no-color")
	}
}

func TestStatusAndComponentsPlain(t *testing.T) {
	Init(true)
	if StatusLine(StatusSuccess, "ok") != "✓ ok" || StatusMark(StatusFailure) != "✗" {
		t.Fatalf("status = %q / %q", StatusLine(StatusSuccess, "ok"), StatusMark(StatusFailure))
	}
	table := NewTable("NAME", "COUNT").Right(1).Row("alpha", "1").Footer("TOTAL", "1").Render()
	if strings.Contains(table, "\x1b[") || !strings.Contains(table, "─") || !strings.Contains(table, "TOTAL") {
		t.Fatalf("table = %q", table)
	}
	tree := Tree(".", "eval.yaml", "sub/file.yaml")
	if strings.Contains(tree, "\x1b[") || !strings.Contains(tree, "eval.yaml") || !strings.Contains(tree, "├──") {
		t.Fatalf("tree = %q", tree)
	}
	panel := Panel("Title", "body line", 40)
	if strings.Contains(panel, "\x1b[") || !strings.Contains(panel, "Title") || !strings.Contains(panel, "body line") {
		t.Fatalf("panel = %q", panel)
	}
}
