package drivers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
)

// B13: builtin honors google BaseURL and enforces max_usd in real time.
func TestB13BuiltinGoogleBaseURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hello-google"}]}}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2}}`)
	}))
	defer srv.Close()
	agent := &config.Agent{Name: "solver", Driver: "builtin", Tools: []string{"none"}, Limits: config.Limits{MaxSteps: 1}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "hi"}, Workspace: t.TempDir(), Agent: agent,
		Model: &ModelTarget{Provider: "google", ID: "gemini-2.0-flash", Protocol: "google", BaseURL: srv.URL, APIKey: "key"},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" || out.Final != "hello-google" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if gotPath != "/v1beta/models/gemini-2.0-flash:generateContent" {
		t.Fatalf("google BaseURL path = %q", gotPath)
	}
}

func TestB13BuiltinRealtimeMaxUSD(t *testing.T) {
	agent := &config.Agent{Name: "solver", Driver: "builtin", Tools: []string{"list_dir"}, Limits: config.Limits{MaxSteps: 5, MaxUSD: 0.5}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "hi"}, Workspace: t.TempDir(), Agent: agent,
		Model: &ModelTarget{Provider: "mock", ID: "mock", Protocol: "mock", CostInput: 1_000_000, CostOut: 1_000_000},
		Mock:  []config.MockStep{{Tool: "list_dir", Args: map[string]any{"path": "."}}, {Text: "done"}},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || !strings.Contains(out.Error, "max_usd") {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if out.Usage.Steps != 1 {
		t.Fatalf("steps = %d, want breaker after first step", out.Usage.Steps)
	}
}

func TestBuiltinSkillAndWorkspaceTools(t *testing.T) {
	ws := t.TempDir()
	skillDir := filepath.Join(t.TempDir(), "pdf")
	_ = os.MkdirAll(skillDir, 0o755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: pdf\n---\nbody"), 0o644)
	agent := &config.Agent{Name: "solver", Driver: "builtin", Tools: []string{"write_file", "read_file", "list_dir"}, Limits: config.Limits{MaxSteps: 5}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "hi"}, Workspace: ws, Agent: agent, SkillDir: skillDir, SkillName: "pdf",
		Model: &ModelTarget{Provider: "mock", ID: "mock", Protocol: "mock"},
		Mock: []config.MockStep{
			{Tool: "write_file", Args: map[string]any{"path": "out.txt", "content": "ok"}},
			{Tool: "read_file", Args: map[string]any{"path": "out.txt"}},
			{Tool: "load_skill", Args: map[string]any{"name": "pdf"}},
			{Text: "finished"},
		},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" || out.Final != "finished" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "out.txt")); string(b) != "ok" {
		t.Fatalf("write_file result = %q", b)
	}
}

// B12: builtin shell tool runs in a process group and kills grandchildren on timeout.
func TestB12ShellKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix process group test")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err := runShell(ctx, dir, "sleep 30 & echo $! > child.pid; wait")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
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

func TestBuiltinSendsAgentInstruction(t *testing.T) {
	var gotSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if m.Role == "system" {
				gotSystem, _ = m.Content.(string)
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "CUSTOM AGENT INSTRUCTION", Tools: []string{"none"}, Limits: config.Limits{MaxSteps: 1}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "hi", System: "CASE SYSTEM"}, Workspace: t.TempDir(), Agent: agent,
		Model: &ModelTarget{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1"},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" || out.Final != "ok" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if !strings.Contains(gotSystem, "CUSTOM AGENT INSTRUCTION") || !strings.Contains(gotSystem, "CASE SYSTEM") {
		t.Fatalf("system prompt = %q, want agent instruction and case system", gotSystem)
	}
}

var _ = json.Marshal
