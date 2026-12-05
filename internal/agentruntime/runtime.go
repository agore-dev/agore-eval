// Package agentruntime drives the built-in agent used for benchmark cases.
// The public configuration calls it "builtin"; the current implementation is
// based on ADK Go and is intentionally isolated behind this package.
package agentruntime

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/openai/openai-go/v3/option"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/anthropicmodel"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/skilltoolset"
	"google.golang.org/adk/v2/tool/skilltoolset/skill"
	"google.golang.org/genai"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/session"
)

const defaultInstruction = "You are an evaluation agent. Work only in the workspace. " +
	"Use the available tools when they help. When finished, output the final answer only."

// Input is one built-in agent run for a Case × Cell × Trial.
type Input struct {
	RunID      string
	ResultID   string
	Case       core.CaseSpec
	TurnInputs []string
	Workspace  string
	Agent      *config.Agent
	Model      *models.Resolved
	ModelName  string
	Mock       []config.MockStep
	SkillDir   string
	SkillName  string
	Cell       core.Cell
	Benchmark  string
	Timeout    time.Duration
	Session    *session.Session
	Record     func(session.Record)
	// MCPURL, when set, points at the loopback MCP gateway. Its tools are
	// registered alongside the builtin file and shell tools.
	MCPURL  string
	MCPName string
	// MCP attributes gateway records to the current turn.
	MCP *mcpgateway.Endpoint
}

// Run executes the built-in agent and returns its final answer, usage, and
// observation events.
func Run(ctx context.Context, in Input) (*core.Outcome, error) {
	if in.Agent == nil {
		return nil, fmt.Errorf("builtin agent requires an agent definition")
	}
	if in.Model == nil {
		return nil, fmt.Errorf("agent %q: builtin driver requires a model", in.Agent.Metadata.Name)
	}
	llm, err := newLLM(ctx, in)
	if err != nil {
		return nil, err
	}
	tools, err := buildTools(ctx, in)
	if err != nil {
		return nil, err
	}
	toolsets, closers, err := buildToolsets(ctx, in)
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, closer := range closers {
			_ = closer.Close()
		}
	}()

	agentCfg := llmagent.Config{
		Name:        "agore-eval",
		Description: "Built-in benchmark agent",
		Model:       llm,
		Instruction: instruction(in.Agent),
		Tools:       tools,
		Toolsets:    toolsets,
	}
	if in.Agent.Driver.Temperature != nil || (in.Model != nil && in.Model.Limits.Output > 0) {
		genCfg := &genai.GenerateContentConfig{}
		if in.Agent.Driver.Temperature != nil {
			t := float32(*in.Agent.Driver.Temperature)
			genCfg.Temperature = &t
		}
		if in.Model != nil && in.Model.Limits.Output > 0 {
			genCfg.MaxOutputTokens = int32(in.Model.Limits.Output)
		}
		agentCfg.GenerateContentConfig = genCfg
	}
	a, err := llmagent.New(agentCfg)
	if err != nil {
		return nil, fmt.Errorf("create builtin agent: %w", err)
	}
	r, err := runner.NewInMemory("agore-eval", a)
	if err != nil {
		return nil, fmt.Errorf("create builtin runner: %w", err)
	}

	if in.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, in.Timeout)
		defer cancel()
	}
	start := time.Now()
	out := &core.Outcome{}
	maxCalls := 50
	if in.Agent.Limits.MaxSteps > 0 {
		maxCalls = in.Agent.Limits.MaxSteps
	}
	inputs := in.TurnInputs
	if len(inputs) == 0 {
		inputs = []string{in.Case.Input}
	}
	var (
		steps     int
		lastFinal string
		current   int
	)
	record := func(rec session.Record) {
		if in.Session != nil {
			_, _ = in.Session.Append(rec)
			return
		}
		if in.Record != nil {
			in.Record(rec)
		}
	}
	recordPayload := func(rec session.Record, b []byte) {
		if in.Session != nil {
			_, _ = in.Session.EmitPayload(rec, b)
			return
		}
		if in.Record != nil {
			in.Record(rec)
		}
	}

	for i, input := range inputs {
		current = i + 1
		if in.MCP != nil {
			in.MCP.SetTurn(current)
		}
		recordPayload(session.Record{Type: session.TypeMessage, Turn: current, Attrs: map[string]any{
			session.AttrMessageRole: "user",
		}}, []byte(input))
		msg := &genai.Content{
			Role:  genai.RoleUser,
			Parts: []*genai.Part{{Text: input}},
		}
		var (
			lastText string
			final    string
		)
		turnErr := ""
		for ev, runErr := range r.Run(ctx, "benchmark", in.ResultID, msg, agent.RunConfig{MaxLLMCalls: maxCalls}) {
			if runErr != nil {
				turnErr = runErr.Error()
				break
			}
			if ev == nil {
				continue
			}
			if ev.ErrorMessage != "" {
				turnErr = ev.ErrorMessage
				break
			}
			if ev.UsageMetadata != nil {
				out.Usage.InputTokens += int(ev.UsageMetadata.PromptTokenCount)
				out.Usage.OutputTokens += int(ev.UsageMetadata.CandidatesTokenCount)
				steps++
			}
			if ev.Content == nil {
				continue
			}
			for _, part := range ev.Content.Parts {
				if part == nil {
					continue
				}
				if part.Text != "" {
					lastText = part.Text
					if ev.IsFinalResponse() {
						final = part.Text
					}
				}
				if fc := part.FunctionCall; fc != nil {
					attrs := map[string]any{
						"gen_ai.operation.name":      "execute_tool",
						"gen_ai.tool.name":           fc.Name,
						"gen_ai.tool.call.arguments": fc.Args,
					}
					if fc.ID != "" {
						attrs["gen_ai.tool.call.id"] = fc.ID
					}
					if fc.Name == "load_skill" {
						if name, ok := fc.Args["name"].(string); ok {
							attrs["gen_ai.skill.name"] = name
						}
					}
					record(session.Record{Type: session.TypeToolCall, Turn: current, Span: fc.ID, Status: "ok", Attrs: attrs})
				}
				if fr := part.FunctionResponse; fr != nil {
					status := "ok"
					if _, ok := fr.Response["error"]; ok {
						status = "error"
					}
					attrs := map[string]any{
						"gen_ai.operation.name":   "execute_tool",
						"gen_ai.tool.name":        fr.Name,
						"gen_ai.tool.call.result": fr.Response,
					}
					if fr.ID != "" {
						attrs["gen_ai.tool.call.id"] = fr.ID
					}
					record(session.Record{Type: session.TypeToolResult, Turn: current, Span: fr.ID, Status: status, Attrs: attrs})
				}
			}
		}
		if final == "" {
			final = lastText
		}
		lastFinal = final
		if final != "" {
			recordPayload(session.Record{Type: session.TypeMessage, Turn: current, Attrs: map[string]any{
				session.AttrMessageRole: "assistant",
			}}, []byte(final))
		}

		if in.Session != nil {
			if tree, err := in.Session.Workspace.Snapshot(in.Workspace); err == nil {
				_, _ = in.Session.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: current, Attrs: map[string]any{
					session.AttrWorkspaceTree: tree,
				}})
			}
		}
		if turnErr != "" {
			out.Error = turnErr
			break
		}
	}
	out.Final = lastFinal
	out.Usage.Steps = steps
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}

func instruction(a *config.Agent) string {
	if text := strings.TrimSpace(a.Driver.Instruction); text != "" {
		return text
	}
	return defaultInstruction
}

func newLLM(ctx context.Context, in Input) (model.LLM, error) {
	switch strings.ToLower(in.Model.Protocol) {
	case "mock":
		return newMockLLM(in.Mock), nil
	case "openai", "openai-compatible", "openai_compatible":
		opts := []option.RequestOption{}
		if isDeepSeek(in.Model) && in.Model.Limits.Output > 0 {
			// DeepSeek ignores max_completion_tokens and falls back to a 64K
			// output cap, which can be consumed entirely by reasoning. Its API
			// honors max_tokens instead.
			opts = append(opts,
				option.WithJSONSet("max_tokens", in.Model.Limits.Output),
				option.WithJSONDel("max_completion_tokens"),
			)
		}
		return openaimodel.NewModel(ctx, in.Model.ID, &openaimodel.ClientConfig{
			APIKey:     apiKey(in.Model),
			BaseURL:    in.Model.BaseURL,
			API:        openaimodel.APIChatCompletions,
			HTTPClient: httpClient(in.Model.Headers),
			Options:    opts,
		})
	case "anthropic", "claude":
		return anthropicmodel.NewModel(ctx, in.Model.ID, anthropicmodel.ClientConfig{
			APIKey:     apiKey(in.Model),
			BaseURL:    in.Model.BaseURL,
			HTTPClient: httpClient(in.Model.Headers),
		})
	case "google", "gemini", "google-generative-ai":
		return gemini.NewModel(ctx, in.Model.ID, &genai.ClientConfig{
			APIKey:     apiKey(in.Model),
			HTTPClient: httpClient(in.Model.Headers),
		})
	default:
		return nil, fmt.Errorf("model %s: builtin agent does not support protocol %q", in.Model.String(), in.Model.Protocol)
	}
}

func apiKey(m *models.Resolved) string {
	if m == nil || m.APIKeyEnv == "" {
		return ""
	}
	return os.Getenv(m.APIKeyEnv)
}

func httpClient(headers map[string]string) *http.Client {
	if len(headers) == 0 {
		return nil
	}
	return &http.Client{Transport: headerTransport{base: http.DefaultTransport, headers: headers}}
}

type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for key, value := range t.headers {
		clone.Header.Set(key, value)
	}
	return t.base.RoundTrip(clone)
}

func buildToolsets(ctx context.Context, in Input) ([]tool.Toolset, []io.Closer, error) {
	var (
		toolsets []tool.Toolset
		closers  []io.Closer
	)
	if in.SkillDir != "" {
		source := skill.NewFileSystemSource(os.DirFS(dirOf(in.SkillDir)))
		ts, err := skilltoolset.New(ctx, skilltoolset.Config{Source: source})
		if err != nil {
			return nil, nil, fmt.Errorf("load skill toolset: %w", err)
		}
		toolsets = append(toolsets, ts)
	}
	return toolsets, closers, nil
}

func templateData(in Input) config.TemplateData {
	data := config.TemplateData{
		Case:      in.Case,
		Workspace: in.Workspace,
		Cell:      in.Cell,
		Benchmark: struct{ Name string }{in.Benchmark},
		Env:       config.Environment(),
	}
	data.Run.ID = in.RunID
	data.Agent.Name = in.Agent.Metadata.Name
	data.Skill.Name = in.SkillName
	data.Skill.Dir = in.SkillDir
	if in.Model != nil {
		data.Model.Provider = in.Model.Provider
		data.Model.ID = in.Model.ID
		data.Model.Ref = in.ModelName
		if data.Model.Ref == "" {
			data.Model.Ref = in.Model.String()
		}
		data.Model.Protocol = in.Model.Protocol
		data.Model.BaseURL = in.Model.BaseURL
		data.Model.APIKey = apiKey(in.Model)
		data.Model.APIKeyEnv = in.Model.APIKeyEnv
		data.Model.Context = in.Model.Limits.Context
		data.Model.Output = in.Model.Limits.Output
	}
	return data
}

func isDeepSeek(m *models.Resolved) bool {
	return m != nil && strings.HasPrefix(strings.ToLower(m.ID), "deepseek")
}
