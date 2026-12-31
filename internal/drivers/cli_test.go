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
	"github.com/agore-dev/agore-eval/internal/planes/llmproxy"
	"github.com/agore-dev/agore-eval/internal/session"
)

func TestCLIHelperProcess(t *testing.T) {
	if os.Getenv("AGORE_CLI_HELPER") != "1" {
		t.Skip("helper process")
	}
	base := os.Getenv("OPENAI_BASE_URL")
	if base == "" {
		fmt.Print("missing OPENAI_BASE_URL")
		os.Exit(2)
	}
	input, turn, sessionID := os.Getenv("HELPER_INPUT"), os.Getenv("HELPER_TURN"), os.Getenv("HELPER_SESSION")
	attempts := 1
	if os.Getenv("HELPER_MODE") == "loop" {
		attempts = 20
	}
	text := ""
	for i := 0; i < attempts; i++ {
		body, _ := json.Marshal(map[string]any{
			"model": "client-model", "messages": []any{map[string]any{"role": "user", "content": input}},
		})
		req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(base, "/")+"/chat/completions", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key := os.Getenv("OPENAI_API_KEY"); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(req)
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
		t.Fatal(err)
	}
	return &config.Agent{
		Name: "cli-agent", Driver: "cli",
		Command: []string{exe, "-test.run=TestCLIHelperProcess"},
		Env: map[string]string{
			"AGORE_CLI_HELPER": "1", "HELPER_MODE": mode, "HELPER_INPUT": "{{ .Input }}",
			"HELPER_TURN": "{{ .Turn }}", "HELPER_SESSION": "{{ .SessionID }}",
		},
		Limits: limits,
	}
}

func cliTestContext(t *testing.T, agent *config.Agent, model *ModelTarget, mock []config.MockStep, turns []core.TurnSpec) *Context {
	t.Helper()
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "res_test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	cmd := []string(nil)
	return &Context{
		RunID: "run_test", ResultID: "res_test", Case: core.CaseSpec{ID: "case-1", Turns: turns},
		Workspace: t.TempDir(), Agent: agent, Model: model, Mock: mock, Session: sess,
		Env: map[string]string{}, Timeout: 30 * time.Second, Template: config.TemplateData{}, Command: cmd,
	}
}

func cliRecordsOfType(sess *session.Session, typ session.Type) []session.Record {
	records, _ := sess.Records()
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
	mock := []config.MockStep{{Tool: "read_file", Args: map[string]any{"path": "a.txt"}}, {Text: "done"}}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{{Input: "first turn"}, {Input: "second turn"}})
	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil || out.Error != "" {
		t.Fatalf("Run err=%v outcome=%+v", err, out)
	}
	if !strings.Contains(out.Final, "turn=2 session=res_test text=done") {
		t.Fatalf("final = %q", out.Final)
	}
	if out.Usage.Steps != 2 || out.Usage.InputTokens == 0 {
		t.Fatalf("usage = %+v", out.Usage)
	}
	user, assistant := 0, 0
	for _, rec := range cliRecordsOfType(rc.Session, session.TypeMessage) {
		switch fmt.Sprint(rec.Attrs[session.AttrMessageRole]) {
		case "user":
			user++
		case "assistant":
			assistant++
		}
	}
	if user != 2 || assistant != 2 || len(cliRecordsOfType(rc.Session, session.TypeModel)) != 4 {
		t.Fatalf("messages user=%d assistant=%d model=%d", user, assistant, len(cliRecordsOfType(rc.Session, session.TypeModel)))
	}
	calls := cliRecordsOfType(rc.Session, session.TypeToolCall)
	if len(calls) != 1 || calls[0].Attrs["gen_ai.tool.name"] != "read_file" {
		t.Fatalf("tool calls = %+v", calls)
	}
}

func TestCLIMaxStepsBreaksProcess(t *testing.T) {
	target := &ModelTarget{Protocol: "mock", ID: "mock-model"}
	agent := cliTestAgent(t, "loop", config.Limits{MaxSteps: 1})
	mock := make([]config.MockStep, 8)
	for i := range mock {
		mock[i] = config.MockStep{Text: "ok"}
	}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{{Input: "go"}})
	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil || !strings.Contains(out.Error, "max_steps") || len(cliRecordsOfType(rc.Session, session.TypeError)) == 0 {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
}

func TestCLIMaxUSDBreaksProcess(t *testing.T) {
	target := &ModelTarget{Protocol: "mock", ID: "mock-model", CostInput: 1_000_000, CostOut: 1_000_000}
	agent := cliTestAgent(t, "loop", config.Limits{MaxUSD: 0.5})
	mock := make([]config.MockStep, 8)
	for i := range mock {
		mock[i] = config.MockStep{Text: "expensive"}
	}
	rc := cliTestContext(t, agent, target, mock, []core.TurnSpec{{Input: "go"}})
	out, err := (CLI{}).Run(context.Background(), rc)
	if err != nil || !strings.Contains(out.Error, "max_usd") {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
}

// B12: cancellation is reported as canceled, never as a timeout.
func TestB12CLICanceledIsNotTimeout(t *testing.T) {
	agent := &config.Agent{Name: "cli", Driver: "cli", Command: []string{"sh", "-c", "sleep 5"}, Limits: config.Limits{TimeoutS: 30}}
	rc := cliTestContext(t, agent, nil, nil, []core.TurnSpec{{Input: "go"}})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	out, err := (CLI{}).Run(ctx, rc)
	if err != nil || !strings.Contains(out.Error, "canceled") || strings.Contains(out.Error, "timed out") {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
}

func TestCLITargetPropagatesTimeoutAndMaxTokens(t *testing.T) {
	rc := &Context{Model: &ModelTarget{
		Protocol: "openai", ID: "m", BaseURL: "https://upstream.example/v1",
		Timeout: 7 * time.Second, MaxTokens: 123, Output: 4096,
	}}
	target := cliTarget(rc)
	if target == nil || target.Timeout != 7*time.Second || target.MaxTokens != 123 || target.OutputLimit != 4096 {
		t.Fatalf("target = %+v", target)
	}
}

func TestInjectProxyEnvInjectsConfiguredProviderKeyAndBaseURL(t *testing.T) {
	srv, err := llmproxy.Start(llmproxy.Config{Target: &llmproxy.Target{Protocol: "mock", ID: "mock"}})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	env := map[string]string{"DEEPSEEK_API_KEY": "host-key"}
	injectProxyEnv(env, srv, "DEEPSEEK_API_KEY")
	if env["DEEPSEEK_API_KEY"] != srv.Token() {
		t.Fatalf("DEEPSEEK_API_KEY = %q, want proxy token", env["DEEPSEEK_API_KEY"])
	}
	if env["AGORE_EVAL_MODEL_BASE_URL"] != srv.BaseURL() {
		t.Fatalf("AGORE_EVAL_MODEL_BASE_URL = %q, want %q", env["AGORE_EVAL_MODEL_BASE_URL"], srv.BaseURL())
	}
	for _, key := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY"} {
		if env[key] != srv.Token() {
			t.Fatalf("%s = %q, want proxy token", key, env[key])
		}
	}
}
