package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
)

type AgentKey struct {
	Driver                  string            `json:"driver"`
	Command                 []string          `json:"command,omitempty"`
	Env                     map[string]string `json:"env,omitempty"`
	Instruction             string            `json:"instruction,omitempty"`
	Tools                   []string          `json:"tools"`
	Temperature             *float64          `json:"temperature,omitempty"`
	IncludeWorkspaceTree    bool              `json:"include_workspace_tree"`
	WorkspaceTreeMaxEntries int               `json:"workspace_tree_max_entries"`
	Skills                  map[string]any    `json:"skills,omitempty"`
	MCP                     map[string]any    `json:"mcp,omitempty"`
	Limits                  map[string]any    `json:"limits"`
}

type MockStepKey struct {
	Tool string         `json:"tool,omitempty"`
	Args map[string]any `json:"args,omitempty"`
	Text string         `json:"text,omitempty"`
}

type ModelKey struct {
	Provider    string            `json:"provider"`
	ID          string            `json:"id"`
	Protocol    string            `json:"protocol"`
	BaseURL     string            `json:"base_url"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"max_tokens"`
	Extra       map[string]any    `json:"extra,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Script      []MockStepKey     `json:"script,omitempty"`
}

type TurnInputKey struct {
	Input string `json:"input"`
}

type CaseKey struct {
	System string         `json:"system,omitempty"`
	Turns  []TurnInputKey `json:"turns"`
	Setup  []string       `json:"setup,omitempty"`
}

type SkillKey struct {
	Name     string `json:"skill_name"`
	TreeHash string `json:"tree_hash"`
}

type MCPKey struct {
	Name      string            `json:"name,omitempty"`
	Transport string            `json:"transport,omitempty"`
	Command   []string          `json:"command,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Lifecycle string            `json:"lifecycle,omitempty"`
}

type RolloutKeyInput struct {
	DriverImplVersion string    `json:"driver_impl_version"`
	Agent             AgentKey  `json:"agent"`
	Model             ModelKey  `json:"model"`
	BenchmarkPrompt   string    `json:"benchmark_prompt,omitempty"`
	Case              CaseKey   `json:"case"`
	FixtureHash       string    `json:"fixture_hash"`
	Skill             *SkillKey `json:"skill"`
	MCP               *MCPKey   `json:"mcp"`
	Trial             int       `json:"trial"`
	Salt              string    `json:"cache_salt"`
}

func IsSensitiveName(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	norm := strings.NewReplacer("-", "", "_", "", ".", "").Replace(upper)
	for _, token := range []string{
		"PASSWORD", "PASS", "PWD", "CREDENTIAL", "CRED", "BEARER", "COOKIE",
		"SESSION", "PRIVATE", "SIGN", "JWT", "KEY", "TOKEN", "SECRET", "AUTH",
	} {
		if strings.Contains(norm, token) {
			return true
		}
	}
	// Match PAT as a token segment or suffix without misclassifying PATH
	// or COMPAT-like names.
	segments := strings.FieldsFunc(upper, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9')
	})
	for _, seg := range segments {
		if seg == "PAT" {
			return true
		}
	}
	if norm == "PAT" || strings.HasSuffix(norm, "PAT") {
		return true
	}
	return false
}

func FilterEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, v := range env {
		if IsSensitiveName(k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func FilterHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, v := range headers {
		if IsSensitiveName(k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func NormalizeBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.User = nil
	u.Fragment = ""
	if u.RawQuery != "" {
		q := u.Query()
		for key := range q {
			if IsSensitiveName(key) {
				q.Del(key)
			}
		}
		u.RawQuery = q.Encode()
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func canonicalHash(payload any) (string, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ComputeRolloutKey(in RolloutKeyInput) (string, error) {
	in.Agent.Env = FilterEnv(in.Agent.Env)
	in.Model.Headers = FilterHeaders(in.Model.Headers)
	in.Model.BaseURL = NormalizeBaseURL(in.Model.BaseURL)
	if in.MCP != nil {
		in.MCP.Env = FilterEnv(in.MCP.Env)
		in.MCP.Headers = FilterHeaders(in.MCP.Headers)
		in.MCP.URL = NormalizeBaseURL(in.MCP.URL)
	}
	type payload struct {
		CacheSchema string `json:"cache_schema"`
		RolloutKeyInput
	}
	return canonicalHash(payload{CacheSchema: SchemaRolloutKey, RolloutKeyInput: in})
}

type TurnEvidence struct {
	Turn int    `json:"turn"`
	Role string `json:"role"`
	Text string `json:"text"`
}

type RolloutEvidence struct {
	Final           string          `json:"final"`
	ExtractedAnswer string          `json:"extracted_answer"`
	Turns           []TurnEvidence  `json:"turns,omitempty"`
	Trajectory      []core.ToolCall `json:"trajectory,omitempty"`
}

type SpecKey struct {
	Ref  string         `json:"ref"`
	ID   string         `json:"id,omitempty"`
	Args map[string]any `json:"args,omitempty"`
}

type JudgeModelKey struct {
	Provider    string            `json:"provider"`
	ID          string            `json:"id"`
	Protocol    string            `json:"protocol"`
	BaseURL     string            `json:"base_url"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"max_tokens"`
	Extra       map[string]any    `json:"extra,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

type ScoreKeyInput struct {
	GraderImplVersion    string
	ScorerType           string
	Spec                 SpecKey
	Rollout              RolloutEvidence
	WorkspacePath        string
	Expected             map[string]any
	Trajectory           any
	Case                 any
	Prompt               string
	RubricHash           string
	WorkspaceInitialHash string
	WorkspaceFinalHash   string
	CommandScriptHash    string
	CommandDirHash       string
	JudgeModels          []JudgeModelKey
	Samples              int
}

func scrubString(s, workspace string) string {
	if workspace == "" || s == "" {
		return s
	}
	clean := filepath.Clean(workspace)
	for _, candidate := range []string{workspace, clean, filepath.ToSlash(clean)} {
		if candidate == "" || candidate == "." || candidate == string(filepath.Separator) {
			continue
		}
		s = strings.ReplaceAll(s, candidate, "{{workspace}}")
	}
	return s
}

func normalizeValue(v any, workspace string) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return scrubValue(out, workspace)
}

func scrubValue(v any, workspace string) any {
	switch t := v.(type) {
	case string:
		return scrubString(t, workspace)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = scrubValue(t[i], workspace)
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i := range t {
			out[i] = scrubString(t[i], workspace)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = scrubValue(val, workspace)
		}
		return out
	case map[string]string:
		out := map[string]string{}
		for k, val := range t {
			out[k] = scrubString(val, workspace)
		}
		return out
	default:
		return v
	}
}

func scrubMap(in map[string]any, workspace string) any {
	if in == nil {
		return nil
	}
	return scrubValue(in, workspace)
}

func scrubTrajectory(in any, workspace string) any {
	if in == nil {
		return nil
	}
	return normalizeValue(in, workspace)
}

func scrubEvidence(in RolloutEvidence, workspace string) RolloutEvidence {
	out := RolloutEvidence{
		Final:           scrubString(in.Final, workspace),
		ExtractedAnswer: scrubString(in.ExtractedAnswer, workspace),
	}
	for _, turn := range in.Turns {
		turn.Text = scrubString(turn.Text, workspace)
		out.Turns = append(out.Turns, turn)
	}
	for _, tc := range in.Trajectory {
		clone := core.ToolCall{ID: tc.ID, Name: tc.Name, Status: tc.Status, Turn: tc.Turn, CallSeq: tc.CallSeq}
		if tc.Args != nil {
			clone.Args, _ = scrubMap(tc.Args, workspace).(map[string]any)
		}
		if tc.Result != nil {
			clone.Result, _ = scrubMap(tc.Result, workspace).(map[string]any)
		}
		out.Trajectory = append(out.Trajectory, clone)
	}
	return out
}

func ComputeScoreKey(in ScoreKeyInput) (string, error) {
	ws := in.WorkspacePath
	rollout := scrubEvidence(in.Rollout, ws)
	spec := SpecKey{Ref: scrubString(in.Spec.Ref, ws), ID: scrubString(in.Spec.ID, ws)}
	if in.Spec.Args != nil {
		normalized, _ := scrubMap(in.Spec.Args, ws).(map[string]any)
		spec.Args = normalized
	}
	payload := map[string]any{
		"cache_schema":        SchemaScoreKey,
		"grader_impl_version": in.GraderImplVersion,
		"scorer_type":         in.ScorerType,
		"spec":                spec,
		"rollout":             rollout,
	}
	switch in.ScorerType {
	case "llm_judge":
		models := make([]JudgeModelKey, 0, len(in.JudgeModels))
		for _, m := range in.JudgeModels {
			m.BaseURL = NormalizeBaseURL(m.BaseURL)
			m.Headers = FilterHeaders(m.Headers)
			models = append(models, m)
		}
		payload["prompt"] = scrubString(in.Prompt, ws)
		payload["rubric_hash"] = in.RubricHash
		payload["judge_models"] = models
		payload["samples"] = in.Samples
	case "command":
		payload["expected"] = scrubMap(in.Expected, ws)
		payload["trajectory"] = scrubTrajectory(in.Trajectory, ws)
		payload["case"] = normalizeValue(in.Case, ws)
		payload["workspace_initial_hash"] = in.WorkspaceInitialHash
		payload["workspace_final_hash"] = in.WorkspaceFinalHash
		payload["command_script_hash"] = in.CommandScriptHash
		payload["command_dir_hash"] = in.CommandDirHash
	default:
		payload["expected"] = scrubMap(in.Expected, ws)
		payload["trajectory"] = scrubTrajectory(in.Trajectory, ws)
		payload["prompt"] = scrubString(in.Prompt, ws)
		payload["rubric_hash"] = in.RubricHash
		payload["workspace_initial_hash"] = in.WorkspaceInitialHash
		payload["workspace_final_hash"] = in.WorkspaceFinalHash
		payload["command_script_hash"] = in.CommandScriptHash
		payload["command_dir_hash"] = in.CommandDirHash
		payload["judge_models"] = in.JudgeModels
		payload["samples"] = in.Samples
	}
	return canonicalHash(payload)
}

func IsCacheableScorer(ref string) bool {
	return ref == "llm_judge" || ref == "command"
}
