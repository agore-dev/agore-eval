package drivers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
)

func toolByName(t *testing.T, rc *Context, name string) builtinTool {
	t.Helper()
	tools, _, err := rc.buildTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.def.Name == name {
			return tool
		}
	}
	t.Fatalf("tool %q not found", name)
	return builtinTool{}
}

func TestBuiltinToolsRejectSymlinkEscapeAndWriteLimit(t *testing.T) {
	ws := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("OUTSIDE"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	agent := &config.Agent{Name: "a", Driver: "builtin", Tools: []string{"read_file", "write_file", "list_dir"}}
	rc := &Context{Workspace: ws, Agent: agent}

	readTool := toolByName(t, rc, "read_file")
	if _, err := readTool.run(context.Background(), map[string]any{"path": "link.txt"}); err == nil {
		t.Fatal("read_file followed symlink outside workspace")
	}
	writeTool := toolByName(t, rc, "write_file")
	if _, err := writeTool.run(context.Background(), map[string]any{"path": "link.txt", "content": "pwn"}); err == nil {
		t.Fatal("write_file followed symlink outside workspace")
	}
	if b, _ := os.ReadFile(outside); string(b) != "OUTSIDE" {
		t.Fatalf("outside file was modified: %q", b)
	}
	listTool := toolByName(t, rc, "list_dir")
	if _, err := listTool.run(context.Background(), map[string]any{"path": "link.txt"}); err == nil {
		t.Fatal("list_dir followed symlink")
	}
	if _, err := writeTool.run(context.Background(), map[string]any{"path": "big.txt", "content": strings.Repeat("x", maxWriteBytes+1)}); err == nil {
		t.Fatal("write_file accepted content above limit")
	}
}

func TestRunShellIsolatesHomeAndTemp(t *testing.T) {
	hostHome := filepath.Join(t.TempDir(), "host-home")
	hostTmp := filepath.Join(t.TempDir(), "host-tmp")
	_ = os.MkdirAll(hostHome, 0o755)
	_ = os.MkdirAll(hostTmp, 0o755)
	t.Setenv("HOME", hostHome)
	t.Setenv("TMPDIR", hostTmp)
	t.Setenv("AGORE_HOST_SECRET", "SHOULD-NOT-LEAK")
	res, err := runShell(context.Background(), t.TempDir(), `printf '%s|%s|%s' "$HOME" "$TMPDIR" "${AGORE_HOST_SECRET:-}"`)
	if err != nil {
		t.Fatal(err)
	}
	out := res["output"].(string)
	for _, bad := range []string{hostHome, hostTmp, "SHOULD-NOT-LEAK"} {
		if strings.Contains(out, bad) {
			t.Fatalf("shell leaked %q: %q", bad, out)
		}
	}
}

func TestCLIRunStrictEnvKeepsExplicitConfig(t *testing.T) {
	hostHome := filepath.Join(t.TempDir(), "host-home")
	_ = os.MkdirAll(hostHome, 0o755)
	t.Setenv("HOME", hostHome)
	t.Setenv("AGORE_HOST_SECRET", "SHOULD-NOT-LEAK")
	agent := &config.Agent{
		Name: "cli-agent", Driver: "cli",
		Command: []string{"sh", "-c", `printf '%s|%s|%s' "$HOME" "${AGORE_HOST_SECRET:-}" "$EXPLICIT"`},
		Env:     map[string]string{"EXPLICIT": "kept"},
	}
	rc := &Context{
		Case:      core.CaseSpec{ID: "c", Turns: []core.TurnSpec{{Input: "hi"}}},
		Workspace: t.TempDir(), Agent: agent, Env: map[string]string{}, Timeout: 30 * time.Second,
	}
	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if strings.Contains(out.Final, hostHome) || strings.Contains(out.Final, "SHOULD-NOT-LEAK") {
		t.Fatalf("cli leaked host env: %q", out.Final)
	}
	if !strings.HasSuffix(out.Final, "|kept") {
		t.Fatalf("explicit env was dropped: %q", out.Final)
	}
}
