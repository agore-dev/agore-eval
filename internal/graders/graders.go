package graders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

type Grader interface {
	ID() string
	Kind() core.GraderKind
	Dimensions() []string
	Grade(ctx context.Context, gc *core.GradeContext) (core.Score, error)
}

type Builtin struct {
	Ref  string
	Args map[string]any
}

func (b Builtin) ID() string { return b.Ref }

func (b Builtin) Kind() core.GraderKind {
	switch b.Ref {
	case "llm_judge":
		return core.GraderLLM
	default:
		return core.GraderProgrammatic
	}
}

func (b Builtin) Dimensions() []string {
	switch b.Ref {
	case "max_usd", "max_steps", "max_latency":
		return []string{"efficiency"}
	case "trajectory":
		return []string{"trajectory"}
	default:
		return []string{"correctness"}
	}
}

func (b Builtin) Grade(ctx context.Context, gc *core.GradeContext) (core.Score, error) {
	score := core.Score{
		GraderID:   b.Ref,
		Kind:       string(b.Kind()),
		Dimension:  b.Dimensions()[0],
		Status:     "scored",
		Confidence: 1,
	}
	pass := false
	rationale := ""

	switch b.Ref {
	case "exact":
		want := argString(b.Args, "value")
		if want == "" {
			want = fmt.Sprint(gc.Case.Expected["output"])
		}
		pass = strings.TrimSpace(graderText(gc)) == strings.TrimSpace(want)
		rationale = fmt.Sprintf("answer == %q", want)

	case "contains":
		want := argString(b.Args, "text")
		if want == "" {
			want = fmt.Sprint(gc.Case.Expected["contains"])
		}
		pass = strings.Contains(graderText(gc), want)
		rationale = fmt.Sprintf("answer contains %q", want)

	case "regex":
		pattern := argString(b.Args, "pattern")
		re, err := regexp.Compile(pattern)
		if err != nil {
			return score, fmt.Errorf("regex: %w", err)
		}
		pass = re.MatchString(graderText(gc))
		rationale = "answer matches " + pattern

	case "file_exists":
		path := filepath.Join(gc.Workspace, argString(b.Args, "path"))
		_, err := os.Stat(path)
		pass = err == nil
		rationale = "file exists: " + path

	case "file_contains":
		path := filepath.Join(gc.Workspace, argString(b.Args, "path"))
		bts, err := os.ReadFile(path)
		if err != nil {
			rationale = "read file: " + err.Error()
			break
		}
		want := argString(b.Args, "text")
		pass = strings.Contains(string(bts), want)
		rationale = fmt.Sprintf("%s contains %q", argString(b.Args, "path"), want)

	case "file_equals":
		path := filepath.Join(gc.Workspace, argString(b.Args, "path"))
		bts, err := os.ReadFile(path)
		if err != nil {
			rationale = "read file: " + err.Error()
			break
		}
		want := argString(b.Args, "text")
		pass = strings.TrimSpace(string(bts)) == strings.TrimSpace(want)
		rationale = argString(b.Args, "path") + " equals expected"

	case "command":
		return runCommand(ctx, b.Args, gc)

	case "max_usd":
		max := argFloat(b.Args, "value")
		pass = gc.Usage.CostUSD <= max
		rationale = fmt.Sprintf("cost %.4f <= %.4f", gc.Usage.CostUSD, max)

	case "max_steps":
		max := argInt(b.Args, "value")
		pass = gc.Usage.Steps <= max
		rationale = fmt.Sprintf("steps %d <= %d", gc.Usage.Steps, max)

	case "max_latency":
		max := argInt(b.Args, "value")
		pass = gc.Usage.LatencyMS <= int64(max)
		rationale = fmt.Sprintf("latency %dms <= %dms", gc.Usage.LatencyMS, max)

	case "llm_judge":
		return runLLMJudge(ctx, b.Args, gc)

	case "trajectory":
		return gradeTrajectory(gc, b.Args)

	default:
		return score, fmt.Errorf("unknown grader %q", b.Ref)
	}

	if pass {
		score.Value = 1
		score.Label = "pass"
	} else {
		score.Label = "fail"
	}
	score.Rationale = rationale
	return score, nil
}

func RunSpecs(ctx context.Context, specs []core.GraderSpec, gc *core.GradeContext) ([]core.Score, error) {
	var out []core.Score
	for _, spec := range specs {
		g := Builtin{Ref: spec.Ref, Args: spec.Args}
		s, err := g.Grade(ctx, gc)
		if err != nil {
			s = core.Score{
				GraderID:  spec.Ref,
				Kind:      string(g.Kind()),
				Dimension: g.Dimensions()[0],
				Status:    "error",
				Label:     "error",
				Rationale: err.Error(),
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// graderEnv gives command graders a minimal environment instead of inheriting
// judge/provider credentials from the harness process.
func graderEnv() []string {
	env := []string{}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	return env
}

// graderText returns the benchmark-normalized answer when available, and the
// raw final response otherwise. It keeps exact/contains/regex working for
// benchmarks that do not configure answer extraction.
func graderText(gc *core.GradeContext) string {
	if gc != nil && gc.Result != nil && gc.Result.Answer != "" {
		return gc.Result.Answer
	}
	if gc == nil {
		return ""
	}
	return gc.Final
}

type commandRequest struct {
	Schema    string        `json:"schema"`
	Case      core.CaseSpec `json:"case"`
	Final     string        `json:"final"`
	Answer    string        `json:"answer,omitempty"`
	Workspace string        `json:"workspace"`
}

type commandResponse struct {
	Value      *float64 `json:"value"`
	Label      string   `json:"label"`
	Dimension  string   `json:"dimension"`
	Status     string   `json:"status"`
	Rationale  string   `json:"rationale"`
	Confidence float64  `json:"confidence"`
}

const commandTimeout = 60 * time.Second

// runCommand executes an external grader that implements
// agore-eval.grader/v1 over stdin/stdout.
func runCommand(ctx context.Context, args map[string]any, gc *core.GradeContext) (core.Score, error) {
	score := core.Score{
		GraderID:   "command",
		Kind:       string(core.GraderProgrammatic),
		Dimension:  "correctness",
		Status:     "scored",
		Confidence: 1,
	}
	if gc == nil {
		return score, fmt.Errorf("command grader requires a grade context")
	}
	argv := argStrings(args, "command")
	if len(argv) == 0 {
		return score, fmt.Errorf("command grader requires args.command")
	}
	for i, a := range argv {
		if strings.TrimSpace(a) == "" {
			return score, fmt.Errorf("command grader argv[%d] is empty", i)
		}
	}
	baseDir := ""
	workspace := ""
	if gc != nil {
		baseDir = gc.BaseDir
		workspace = gc.Workspace
	}
	if baseDir == "" {
		baseDir = workspace
	}
	if baseDir == "" {
		baseDir = "."
	}
	path := argv[0]
	if !filepath.IsAbs(path) && strings.ContainsAny(path, `/\`) {
		path = filepath.Join(baseDir, path)
	}
	req := commandRequest{
		Schema:    "agore-eval.grader/v1",
		Final:     gc.Final,
		Answer:    graderText(gc),
		Workspace: workspace,
	}
	if gc != nil {
		req.Case = gc.Case
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return score, err
	}
	cctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, path, argv[1:]...)
	cmd.Dir = baseDir
	cmd.Env = graderEnv()
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return score, fmt.Errorf("command grader timed out after %s", commandTimeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return score, fmt.Errorf("command grader failed: %w: %s", err, truncate(msg, 500))
		}
		return score, fmt.Errorf("command grader failed: %w", err)
	}
	var resp commandResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); err != nil {
		return score, fmt.Errorf("command grader returned invalid JSON: %w", err)
	}
	if resp.Value == nil {
		return score, fmt.Errorf("command grader response is missing value")
	}
	if *resp.Value < 0 || *resp.Value > 1 {
		return score, fmt.Errorf("command grader value %.3f is outside [0,1]", *resp.Value)
	}
	score.Value = *resp.Value
	score.Label = resp.Label
	if score.Label == "" {
		score.Label = labelFor(score.Value)
	}
	score.Dimension = resp.Dimension
	if score.Dimension == "" {
		score.Dimension = "correctness"
	}
	score.Status = resp.Status
	if score.Status == "" {
		score.Status = "scored"
	}
	score.Rationale = resp.Rationale
	score.Confidence = resp.Confidence
	if score.Confidence == 0 {
		score.Confidence = 1
	}
	return score, nil
}

func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	v, ok := args[key]
	if !ok {
		return ""
	}
	return fmt.Sprint(v)
}

func argStrings(args map[string]any, key string) []string {
	if args == nil {
		return nil
	}
	v, ok := args[key]
	if !ok {
		return nil
	}
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	case string:
		return []string{t}
	default:
		return []string{fmt.Sprint(t)}
	}
}

func argFloat(args map[string]any, key string) float64 {
	if args == nil {
		return 0
	}
	switch t := args[key].(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case uint64:
		return float64(t)
	default:
		return 0
	}
}

func argInt(args map[string]any, key string) int {
	return int(argFloat(args, key))
}
