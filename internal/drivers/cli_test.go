package drivers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

// TestCLIHelperProcess doubles as the external CLI agent used by the tests.
// When the marker is absent it is skipped during a normal test run.
func TestCLIHelperProcess(t *testing.T) {
	if os.Getenv("AGORE_CLI_HELPER") != "1" {
		t.Skip("helper process")
	}
	base := os.Getenv("OPENAI_BASE_URL")
	if base == "" {
		fmt.Print("missing OPENAI_BASE_URL")
		os.Exit(2)
	}
	input := os.Getenv("HELPER_INPUT")
	turn := os.Getenv("HELPER_TURN")
	sessionID := os.Getenv("HELPER_SESSION")
	attempts := 1
	if os.Getenv("HELPER_MODE") == "loop" {
		attempts = 20
	}
	text := ""
	for i := 0; i < attempts; i++ {
		body, _ := json.Marshal(map[string]any{
			"model":    "client-model",
			"messages": []any{map[string]any{"role": "user", "content": input}},
		})
		resp, err := http.Post(strings.TrimRight(base, "/")+"/chat/completions", "application/json", bytes.NewReader(body))
		if err != nil {
			fmt.Printf("http_error=%v", err)
			os.Exit(3)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			fmt.Printf("limit_status=%d body=%s", resp.StatusCode, raw)
			os.Exit(0)
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		_ = json.Unmarshal(raw, &out)
		if len(out.Choices) > 0 {
			text = out.Choices[0].Message.Content
		}
	}
	fmt.Printf("turn=%s session=%s text=%s", turn, sessionID, text)
	os.Exit(0)
}

func cliTestAgent(t *testing.T, mode string, limits config.Limits) *config.Agent {
	t.Helper()
	exe, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatalf("abs test binary: %v", err)
	}
	return &config.Agent{
		Metadata: core.Metadata{Name: "cli-agent"},
		Driver: config.AgentDriver{
			KindField: "cli",
			Command:   []string{exe, "-test.run=TestCLIHelperProcess"},
			Env: map[string]string{
				"AGORE_CLI_HELPER": "1",
				"HELPER_MODE":      mode,
				"HELPER_INPUT":     "{{ .Input }}",
				"HELPER_TURN":      "{{ .Turn }}",
				"HELPER_SESSION":   "{{ .SessionID }}",
			},
		},
		Limits: limits,
	}
}

func cliTestContext(t *testing.T, agent *config.Agent, model *ModelTarget, mock []config.MockStep, turns []core.TurnSpec, setup []string) *Context {
	t.Helper()
	workspace := t.TempDir()
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "res_test"})
	if err != nil {
		t.Fatalf("session.Create: %v", err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return &Context{
		RunID:     "run_test",
		ResultID:  "res_test",
		Case:      core.CaseSpec{ID: "case-1", Turns: turns, Setup: setup},
		Workspace: workspace,
		Agent:     agent,
		Model:     model,
		Mock:      mock,
		Session:   sess,
		Env:       map[string]string{},
		Timeout:   30 * time.Second,
		Template:  config.TemplateData{},
	}
}

func cliRecordsOfType(sess *session.Session, typ session.Type) []session.Record {
	records, err := sess.Records()
	if err != nil {
		return nil
	}
	var out []session.Record
	for _, rec := range records {
		if rec.Type == typ {
			out = append(out, rec)
		}
	}
	return out
}

func TestCLIMultiTurnMockProxy(t *testing.T) {
	target := &ModelTarget{Protocol: "mock", ID: "mock-model"}
	agent := cliTestAgent(t, "single", config.Limits{})
	mock := []config.MockStep{
		{Tool: "read_file", Args: map[string]any{"path": "a.txt"}},
		{Final: "done"},
	}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{
		{Input: "first turn"},
		{Input: "second turn"},
	}, []string{"echo setup > setup.txt"})

	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Error != "" {
		t.Fatalf("outcome error = %q", out.Error)
	}
	if !strings.Contains(out.Final, "turn=2 session=res_test text=done") {
		t.Fatalf("final = %q", out.Final)
	}
	if b, err := os.ReadFile(filepath.Join(rc.Workspace, "setup.txt")); !os.IsNotExist(err) {
		t.Fatalf("cli driver must not run case setup (runner owns it): %q err=%v", b, err)
	}
	if out.Usage.Steps != 2 || out.Usage.InputTokens == 0 {
		t.Fatalf("usage = %+v", out.Usage)
	}

	userMessages := 0
	assistantMessages := 0
	for _, rec := range cliRecordsOfType(rc.Session, session.TypeMessage) {
		switch fmt.Sprint(rec.Attrs[session.AttrMessageRole]) {
		case "user":
			userMessages++
		case "assistant":
			assistantMessages++
		}
	}
	if userMessages != 2 || assistantMessages != 2 {
		t.Fatalf("messages user=%d assistant=%d", userMessages, assistantMessages)
	}
	if got := len(cliRecordsOfType(rc.Session, session.TypeModel)); got != 4 {
		t.Fatalf("model records = %d, want 4", got)
	}
	calls := cliRecordsOfType(rc.Session, session.TypeToolCall)
	if len(calls) != 1 || fmt.Sprint(calls[0].Attrs["gen_ai.tool.name"]) != "read_file" {
		t.Fatalf("tool calls = %+v", calls)
	}
	snaps := cliRecordsOfType(rc.Session, session.TypeWorkspaceSnapshot)
	if len(snaps) < 2 {
		t.Fatalf("workspace snapshots = %d", len(snaps))
	}
}

func TestCLIMaxStepsBreaksProcess(t *testing.T) {
	target := &ModelTarget{Protocol: "mock", ID: "mock-model"}
	agent := cliTestAgent(t, "loop", config.Limits{MaxSteps: 1})
	mock := make([]config.MockStep, 0, 8)
	for i := 0; i < 8; i++ {
		mock = append(mock, config.MockStep{Final: "ok"})
	}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{{Input: "go"}}, nil)

	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.Error, "max_steps") {
		t.Fatalf("outcome error = %q", out.Error)
	}
	if len(cliRecordsOfType(rc.Session, session.TypeError)) == 0 {
		t.Fatal("missing limit error record")
	}
}

func TestCLIMaxUSDBreaksProcess(t *testing.T) {
	target := &ModelTarget{
		Protocol:  "mock",
		ID:        "mock-model",
		CostInput: 1_000_000,
		CostOut:   1_000_000,
	}
	agent := cliTestAgent(t, "loop", config.Limits{MaxUSD: 0.5})
	mock := make([]config.MockStep, 0, 8)
	for i := 0; i < 8; i++ {
		mock = append(mock, config.MockStep{Final: "expensive"})
	}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{{Input: "go"}}, nil)

	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.Error, "max_usd") {
		t.Fatalf("outcome error = %q", out.Error)
	}
}
