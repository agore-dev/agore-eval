package graders

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/trajectory"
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
	case "trajectory":
		return []string{"trajectory"}
	case "llm_judge":
		return []string{"quality"}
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

	case "file", "file_exists", "file_contains", "file_equals":
		return gradeFile(gc, b.Ref, b.Args)

	case "command":
		return runCommand(ctx, b.Args, gc)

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
		id := spec.SpecID()
		s, err := g.Grade(ctx, gc)
		if err != nil {
			s = core.Score{
				GraderID:  id,
				Kind:      string(g.Kind()),
				Dimension: g.Dimensions()[0],
				Status:    "error",
				Label:     "error",
				Rationale: err.Error(),
			}
		} else {
			s.GraderID = id
		}
		out = append(out, s)
	}
	return out, nil
}

// gradeFile implements the unified file scorer and its compatibility aliases.
// args.path is required; args.contains, args.equals, and args.regex are
// optional conditions that must all hold when present. file_contains and
// file_equals forward their legacy args.text to contains and equals.
func gradeFile(gc *core.GradeContext, ref string, args map[string]any) (core.Score, error) {
	score := core.Score{
		GraderID:   ref,
		Kind:       string(core.GraderProgrammatic),
		Dimension:  "correctness",
		Status:     "scored",
		Confidence: 1,
	}
	rel := argString(args, "path")
	if rel == "" {
		return score, fmt.Errorf("grader %q requires args.path", ref)
	}
	path := rel
	if !filepath.IsAbs(path) {
		path = filepath.Join(gc.Workspace, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			score.Label = "fail"
			score.Rationale = "file not found: " + rel
			return score, nil
		}
		return score, fmt.Errorf("stat %s: %w", rel, err)
	}
	if info.IsDir() {
		score.Label = "fail"
		score.Rationale = "not a file: " + rel
		return score, nil
	}

	contains, hasContains := args["contains"]
	equals, hasEquals := args["equals"]
	pattern, hasRegex := args["regex"]
	switch ref {
	case "file_contains":
		contains, hasContains = args["text"], true
	case "file_equals":
		equals, hasEquals = args["text"], true
	}

	var re *regexp.Regexp
	if hasRegex {
		compiled, err := regexp.Compile(fmt.Sprint(pattern))
		if err != nil {
			return score, fmt.Errorf("grader %q: args.regex is not a valid regular expression: %w", ref, err)
		}
		re = compiled
	}

	if !hasContains && !hasEquals && !hasRegex {
		score.Value = 1
		score.Label = "pass"
		score.Rationale = "file exists: " + rel
		return score, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return score, fmt.Errorf("read %s: %w", rel, err)
	}
	text := string(data)
	var checks []string
	if hasContains {
		want := fmt.Sprint(contains)
		if !strings.Contains(text, want) {
			score.Label = "fail"
			score.Rationale = fmt.Sprintf("%s does not contain %q", rel, want)
			return score, nil
		}
		checks = append(checks, fmt.Sprintf("contains %q", want))
	}
	if hasEquals {
		want := fmt.Sprint(equals)
		if strings.TrimSpace(text) != strings.TrimSpace(want) {
			score.Label = "fail"
			score.Rationale = rel + " does not equal the expected content"
			return score, nil
		}
		checks = append(checks, "equals expected")
	}
	if hasRegex {
		if !re.MatchString(text) {
			score.Label = "fail"
			score.Rationale = fmt.Sprintf("%s does not match %q", rel, re.String())
			return score, nil
		}
		checks = append(checks, fmt.Sprintf("matches %q", re.String()))
	}
	score.Value = 1
	score.Label = "pass"
	score.Rationale = fmt.Sprintf("%s: %s", rel, strings.Join(checks, ", "))
	return score, nil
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
	Schema     string          `json:"schema"`
	Case       core.CaseSpec   `json:"case"`
	Final      string          `json:"final"`
	Answer     string          `json:"answer,omitempty"`
	Workspace  string          `json:"workspace"`
	Trajectory []core.ToolCall `json:"trajectory,omitempty"`
	Usage      core.Usage      `json:"usage"`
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
	tr := gc.Trajectory
	if len(tr.Steps) == 0 && len(gc.Records) > 0 {
		tr = trajectory.Build(gc.Records)
	}
	req := commandRequest{
		Schema:     "agore-eval.grader/v1",
		Case:       gc.Case,
		Final:      gc.Final,
		Answer:     graderText(gc),
		Workspace:  workspace,
		Trajectory: trajectory.ToolCalls(tr),
		Usage:      gc.Usage,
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
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// The command ran and reported failure through its exit code.
			// Score it as a failing grader instead of a framework error.
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = strings.TrimSpace(stdout.String())
			}
			if msg == "" {
				msg = fmt.Sprintf("command exited with %d", exitErr.ExitCode())
			}
			score.Value = 0
			score.Label = "fail"
			score.Rationale = truncate(msg, 500)
			return score, nil
		}
		return score, fmt.Errorf("command grader failed to start: %w", err)
	}
	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 || raw[0] != '{' {
		score.Value = 1
		score.Label = "pass"
		score.Rationale = "command exited with 0"
		return score, nil
	}
	var resp commandResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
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
