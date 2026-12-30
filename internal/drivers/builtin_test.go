package drivers

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestBuiltinSkillL1DisclosureAndReferences(t *testing.T) {
	var requests []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		requests = append(requests, body)
		if len(requests) == 1 {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"load_skill","arguments":"{\"name\":\"pdf\"}"}}]}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"finished"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()

	ws := t.TempDir()
	skillDir := filepath.Join(ws, ".agore-eval", "skills", "pdf")
	if err := os.MkdirAll(filepath.Join(skillDir, "references", "tables"), 0o755); err != nil {
		t.Fatal(err)
	}
	skillMD := "---\nname: pdf\ndescription: Extract text and tables from PDF documents.\n---\n\n# PDF Skill\n\nPDF BODY\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "guide.md"), []byte("guide"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "tables", "columns.md"), []byte("columns"), 0o644); err != nil {
		t.Fatal(err)
	}

	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE INSTRUCTION", Tools: []string{"read_file"}, Limits: config.Limits{MaxSteps: 5}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "extract this pdf"}, Workspace: ws, Agent: agent,
		SkillDir: skillDir, SkillName: "pdf",
		Model: &ModelTarget{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1"},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" || out.Final != "finished" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	msgs, _ := requests[0]["messages"].([]any)
	var system string
	for _, m := range msgs {
		mm, _ := m.(map[string]any)
		if mm["role"] == "system" {
			system, _ = mm["content"].(string)
		}
	}
	for _, want := range []string{
		"pdf",
		"Extract text and tables from PDF documents.",
		"When the user's task matches this skill's description above, you MUST call `load_skill` first",
		"before creating or modifying any files",
		"When the task is clearly unrelated to this skill (for example, a pure code bugfix), do NOT call `load_skill`",
	} {
		if !strings.Contains(system, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, system)
		}
	}
	tools, _ := requests[0]["tools"].([]any)
	var loadSkillDesc string
	var loadSkillParams map[string]any
	paramsFound := false
	for _, tv := range tools {
		tm, _ := tv.(map[string]any)
		fn, _ := tm["function"].(map[string]any)
		if fn["name"] == "load_skill" {
			loadSkillDesc, _ = fn["description"].(string)
			loadSkillParams, paramsFound = fn["parameters"].(map[string]any)
		}
	}
	if !strings.Contains(loadSkillDesc, "pdf") {
		t.Fatalf("load_skill description missing skill name: %q", loadSkillDesc)
	}
	if !paramsFound || loadSkillParams["type"] != "object" {
		t.Fatalf("load_skill parameters = %#v, want object schema", loadSkillParams)
	}
	props, ok := loadSkillParams["properties"].(map[string]any)
	if !ok || len(props) != 0 {
		t.Fatalf("load_skill parameters.properties = %#v, want empty object", loadSkillParams["properties"])
	}

	msgs2, _ := requests[1]["messages"].([]any)
	var toolContent string
	for _, m := range msgs2 {
		mm, _ := m.(map[string]any)
		if mm["role"] == "tool" {
			toolContent, _ = mm["content"].(string)
		}
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(toolContent), &result); err != nil {
		t.Fatalf("tool content is not JSON: %v (%q)", err, toolContent)
	}
	if !strings.Contains(fmt.Sprint(result["content"]), "PDF BODY") {
		t.Fatalf("load_skill content = %v", result["content"])
	}
	refs, _ := result["references"].([]any)
	refSet := map[string]bool{}
	for _, r := range refs {
		refSet[fmt.Sprint(r)] = true
	}
	for _, want := range []string{".agore-eval/skills/pdf/references/guide.md", ".agore-eval/skills/pdf/references/tables/columns.md"} {
		if !refSet[want] {
			t.Fatalf("references = %v, missing %q", refs, want)
		}
	}
	if !strings.Contains(fmt.Sprint(result["hint"]), "read_file") {
		t.Fatalf("hint = %v", result["hint"])
	}
}

func TestBuiltinNoSkillKeepsSystemPromptAndToolsUnchanged(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE INSTRUCTION", Tools: []string{"read_file", "list_dir"}, Limits: config.Limits{MaxSteps: 1}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "plain task", System: "CASE SYSTEM"}, Workspace: t.TempDir(), Agent: agent, SkillName: "none",
		Model: &ModelTarget{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1"},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	msgs, _ := gotBody["messages"].([]any)
	var system string
	for _, m := range msgs {
		mm, _ := m.(map[string]any)
		if mm["role"] == "system" {
			system, _ = mm["content"].(string)
		}
	}
	if system != "BASE INSTRUCTION\n\nCASE SYSTEM" {
		t.Fatalf("system prompt changed without skill: %q", system)
	}
	tools, _ := gotBody["tools"].([]any)
	for _, tv := range tools {
		tm, _ := tv.(map[string]any)
		fn, _ := tm["function"].(map[string]any)
		if fn["name"] == "load_skill" {
			t.Fatalf("load_skill leaked into tool list without skill")
		}
	}
}

func TestBuiltinSkillFrontmatterFallbackToDirName(t *testing.T) {
	skillDir := filepath.Join(t.TempDir(), "fallback-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "skill.md"), []byte("no frontmatter body"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc := &Context{Agent: &config.Agent{Name: "solver", Driver: "builtin"}, SkillDir: skillDir}
	tools, _, err := rc.buildTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tool := range tools {
		if tool.def.Name == "load_skill" {
			found = true
			if !strings.Contains(tool.def.Description, "fallback-skill") {
				t.Fatalf("description = %q", tool.def.Description)
			}
			if tool.def.Parameters == nil || tool.def.Parameters["type"] != "object" {
				t.Fatalf("parameters = %#v, want object schema", tool.def.Parameters)
			}
			if props, ok := tool.def.Parameters["properties"].(map[string]any); !ok || len(props) != 0 {
				t.Fatalf("parameters.properties = %#v, want empty object", tool.def.Parameters["properties"])
			}
			res, err := tool.run(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(fmt.Sprint(res["content"]), "no frontmatter body") {
				t.Fatalf("content = %v", res["content"])
			}
		}
	}
	if !found {
		t.Fatal("load_skill tool missing")
	}
}

func boolPtr(v bool) *bool { return &v }

func builtinSystemPrompt(t *testing.T, agent *config.Agent, rc *Context) string {
	t.Helper()
	var gotSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if msgs, ok := body["messages"].([]any); ok {
			for _, raw := range msgs {
				m, _ := raw.(map[string]any)
				if m["role"] == "system" {
					gotSystem, _ = m["content"].(string)
				}
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	rc.Agent = agent
	if rc.Case.ID == "" {
		rc.Case = core.CaseSpec{ID: "c", Input: "hi"}
	}
	rc.Model = &ModelTarget{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1"}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	return gotSystem
}

func TestBuiltinWorkspaceTreeInjectedByDefaultAndFiltered(t *testing.T) {
	ws := t.TempDir()
	files := []string{
		"README.md", "z.txt",
		"src/main.go", "src/util_test.go",
		"evals/benchmark.yaml", "tests/test_app.py",
		".git/config", ".agore-eval/skills/pdf/SKILL.md", ".agore-skill/cache/x",
		"node_modules/pkg/index.js", "__pycache__/x.pyc", ".venv/bin/python", ".env",
	}
	for _, rel := range files {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE", Tools: []string{"none"}, Limits: config.Limits{MaxSteps: 1}}
	system := builtinSystemPrompt(t, agent, &Context{Workspace: ws})
	wants := []string{
		"Workspace files (",
		"- README.md",
		"- src/",
		"- src/main.go",
		"- z.txt",
	}
	last := -1
	for _, want := range wants {
		idx := strings.Index(system, want)
		if idx < 0 {
			t.Fatalf("system prompt missing %q:\n%s", want, system)
		}
		if idx <= last {
			t.Fatalf("workspace tree entries are not sorted (%q at %d after %d):\n%s", want, idx, last, system)
		}
		last = idx
	}
	secrets := []string{
		".git", ".agore-eval", ".agore-skill", "node_modules", "__pycache__", ".venv",
		"evals/", "tests/", ".env", "SKILL.md", "util_test.go", "benchmark.yaml",
	}
	for _, secret := range secrets {
		if strings.Contains(system, secret) {
			t.Fatalf("system prompt leaked filtered entry %q:\n%s", secret, system)
		}
	}
}

func TestBuiltinWorkspaceTreeExcludesInstalledSkillDir(t *testing.T) {
	ws := t.TempDir()
	skillDir := filepath.Join(ws, "skills", "pdf")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: pdf\ndescription: test\n---\nbody"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "guide.md"), []byte("guide"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE", Tools: []string{"none"}, Limits: config.Limits{MaxSteps: 1}}
	system := builtinSystemPrompt(t, agent, &Context{Workspace: ws, SkillDir: skillDir, SkillName: "pdf"})
	if !strings.Contains(system, "- main.go") {
		t.Fatalf("workspace tree missing main.go:\n%s", system)
	}
	for _, leaked := range []string{"skills/pdf", "SKILL.md", "references/guide.md"} {
		if strings.Contains(system, leaked) {
			t.Fatalf("system prompt leaked installed skill entry %q:\n%s", leaked, system)
		}
	}
}

func TestBuiltinWorkspaceTreeTruncatesAtMaxEntries(t *testing.T) {
	ws := t.TempDir()
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("f%02d.txt", i)
		if err := os.WriteFile(filepath.Join(ws, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE", Tools: []string{"none"},
		WorkspaceTree: config.WorkspaceTreeConfig{MaxEntries: 3}, Limits: config.Limits{MaxSteps: 1}}
	system := builtinSystemPrompt(t, agent, &Context{Workspace: ws})
	for _, want := range []string{"Workspace files (10 files, 0 directories):", "- f00.txt", "- f01.txt", "- f02.txt", "... (7 more entries truncated)"} {
		if !strings.Contains(system, want) {
			t.Fatalf("system prompt missing %q:\n%s", want, system)
		}
	}
	if strings.Contains(system, "f03.txt") {
		t.Fatalf("system prompt was not truncated:\n%s", system)
	}
}

func TestBuiltinWorkspaceTreeCanBeDisabled(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "secret.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	disabled := false
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE", Tools: []string{"none"},
		WorkspaceTree: config.WorkspaceTreeConfig{Enabled: &disabled}, Limits: config.Limits{MaxSteps: 1}}
	system := builtinSystemPrompt(t, agent, &Context{Workspace: ws})
	if system != "BASE" {
		t.Fatalf("system prompt = %q, want BASE without workspace tree", system)
	}
}

func TestBuiltinWorkspaceTreeEmptyWorkspaceSkipsBlock(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "evals"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "evals", "secret.yaml"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	agent := &config.Agent{Name: "solver", Driver: "builtin", Instruction: "BASE", Tools: []string{"none"}, Limits: config.Limits{MaxSteps: 1}}
	system := builtinSystemPrompt(t, agent, &Context{Workspace: ws})
	if strings.Contains(system, "Workspace files") || system != "BASE" {
		t.Fatalf("empty visible workspace should not inject a tree block: %q", system)
	}
}

func TestBuiltinMaxStepsDiagnosticsIncludeLastTool(t *testing.T) {
	agent := &config.Agent{Name: "solver", Driver: "builtin", Tools: []string{"list_dir"}, Limits: config.Limits{MaxSteps: 2}}
	rc := &Context{
		Case: core.CaseSpec{ID: "c", Input: "hi"}, Workspace: t.TempDir(), Agent: agent,
		Model: &ModelTarget{Provider: "mock", ID: "mock", Protocol: "mock"},
		Mock: []config.MockStep{
			{Tool: "list_dir", Args: map[string]any{"path": "."}},
			{Tool: "list_dir", Args: map[string]any{"path": "."}},
			{Text: "done"},
		},
	}
	out, err := (Builtin{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"agent max_steps exceeded", "steps=2", "max_steps=2", "last_tool=list_dir"} {
		if !strings.Contains(out.Error, want) {
			t.Fatalf("error missing %q: %q", want, out.Error)
		}
	}
}
