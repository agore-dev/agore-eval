package graders

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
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
	if b.Ref == "llm_judge" {
		return core.GraderLLM
	}
	return core.GraderProgrammatic
}
func (b Builtin) Dimensions() []string {
	switch b.Ref {
	case "trajectory":
		return []string{"trajectory"}
	case "llm_judge":
		return []string{"quality"}
	}
	return []string{"correctness"}
}
func (b Builtin) Grade(ctx context.Context, gc *core.GradeContext) (core.Score, error) {
	score := core.Score{GraderID: b.Ref, Kind: string(b.Kind()), Dimension: b.Dimensions()[0], Status: "scored", Confidence: 1}
	switch b.Ref {
	case "exact":
		want, err := expectedArg(b.Args, "value", gc.Case.Expected, "output")
		if err != nil {
			return score, err
		}
		score.Value, score.Label, score.Rationale = passValue(strings.TrimSpace(graderText(gc)) == strings.TrimSpace(want)), "", fmt.Sprintf("answer == %q", want)
	case "contains":
		want, err := expectedArg(b.Args, "text", gc.Case.Expected, "contains")
		if err != nil {
			return score, err
		}
		score.Value, score.Label, score.Rationale = passValue(strings.Contains(graderText(gc), want)), "", fmt.Sprintf("answer contains %q", want)
	case "regex":
		pattern := argString(b.Args, "pattern")
		re, err := regexp.Compile(pattern)
		if err != nil {
			return score, fmt.Errorf("regex: %w", err)
		}
		score.Value, score.Label, score.Rationale = passValue(re.MatchString(graderText(gc))), "", "answer matches "+pattern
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
	if score.Label == "" {
		if score.Value == 1 {
			score.Label = "pass"
		} else {
			score.Label = "fail"
		}
	}
	return score, nil
}
func passValue(ok bool) float64 {
	if ok {
		return 1
	}
	return 0
}
func RunSpecs(ctx context.Context, specs []core.GraderSpec, gc *core.GradeContext) ([]core.Score, error) {
	var out []core.Score
	for _, spec := range specs {
		out = append(out, RunSpec(ctx, spec, gc))
	}
	return out, nil
}

// RunSpec grades one rendered GraderSpec using the builtin grader registry.
func RunSpec(ctx context.Context, spec core.GraderSpec, gc *core.GradeContext) core.Score {
	g := Builtin{Ref: spec.Ref, Args: spec.Args}
	id := spec.SpecID()
	s, err := g.Grade(ctx, gc)
	if err != nil {
		return core.Score{GraderID: id, Kind: string(g.Kind()), Dimension: g.Dimensions()[0], Status: "error", Label: "error", Rationale: err.Error()}
	}
	s.GraderID = id
	return s
}

const maxGraderFileBytes = 8 << 20

func gradeFile(gc *core.GradeContext, ref string, args map[string]any) (core.Score, error) {
	score := core.Score{GraderID: ref, Kind: string(core.GraderProgrammatic), Dimension: "correctness", Status: "scored", Confidence: 1}
	rel := argString(args, "path")
	if rel == "" {
		return score, fmt.Errorf("grader %q requires args.path", ref)
	}
	if gc.Workspace == "" {
		return score, fmt.Errorf("grader %q: workspace is not set", ref)
	}
	rel = filepath.Clean(rel)
	if filepath.IsAbs(rel) {
		r, err := filepath.Rel(gc.Workspace, rel)
		if err != nil {
			return score, fmt.Errorf("grader %q: path %s is outside workspace", ref, rel)
		}
		rel = r
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == "." {
		return score, fmt.Errorf("grader %q: path %s is outside workspace", ref, argString(args, "path"))
	}
	root, err := os.OpenRoot(gc.Workspace)
	if err != nil {
		return score, fmt.Errorf("grader %q: open workspace: %w", ref, err)
	}
	defer root.Close()
	rootRel := filepath.ToSlash(rel)
	info, err := root.Lstat(rootRel)
	if err != nil {
		if os.IsNotExist(err) {
			score.Label, score.Rationale = "fail", "file not found: "+argString(args, "path")
			return score, nil
		}
		return score, fmt.Errorf("stat %s: %w", rel, err)
	}
	if info.IsDir() {
		score.Label, score.Rationale = "fail", "not a file: "+argString(args, "path")
		return score, nil
	}
	if !info.Mode().IsRegular() {
		score.Label, score.Rationale = "fail", "not a regular file: "+argString(args, "path")
		return score, nil
	}
	contains, hasContains := args["contains"]
	equals, hasEquals := args["equals"]
	pattern, hasRegex := args["regex"]
	switch ref {
	case "file_contains":
		contains, hasContains = args["text"]
	case "file_equals":
		equals, hasEquals = args["text"]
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
		score.Value, score.Label, score.Rationale = 1, "pass", "file exists: "+argString(args, "path")
		return score, nil
	}
	f, err := root.Open(rootRel)
	if err != nil {
		return score, fmt.Errorf("read %s: %w", rel, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxGraderFileBytes+1))
	if err != nil {
		return score, fmt.Errorf("read %s: %w", rel, err)
	}
	if len(data) > maxGraderFileBytes {
		return score, fmt.Errorf("read %s: file exceeds %d bytes", rel, maxGraderFileBytes)
	}
	text := string(data)
	var checks []string
	if hasContains {
		want := fmt.Sprint(contains)
		if !strings.Contains(text, want) {
			score.Label, score.Rationale = "fail", fmt.Sprintf("%s does not contain %q", rel, want)
			return score, nil
		}
		checks = append(checks, fmt.Sprintf("contains %q", want))
	}
	if hasEquals {
		want := fmt.Sprint(equals)
		if strings.TrimSpace(text) != strings.TrimSpace(want) {
			score.Label, score.Rationale = "fail", rel+" does not equal the expected content"
			return score, nil
		}
		checks = append(checks, "equals expected")
	}
	if hasRegex {
		if !re.MatchString(text) {
			score.Label, score.Rationale = "fail", fmt.Sprintf("%s does not match %q", rel, re.String())
			return score, nil
		}
		checks = append(checks, fmt.Sprintf("matches %q", re.String()))
	}
	score.Value, score.Label, score.Rationale = 1, "pass", fmt.Sprintf("%s: %s", rel, strings.Join(checks, ", "))
	return score, nil
}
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

func runCommand(ctx context.Context, args map[string]any, gc *core.GradeContext) (core.Score, error) {
	score := core.Score{GraderID: "command", Kind: string(core.GraderProgrammatic), Dimension: "correctness", Status: "scored", Confidence: 1}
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
	baseDir, workspace := gc.BaseDir, gc.Workspace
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
	payload, err := json.Marshal(commandRequest{Schema: "agore-eval.grader/v1", Case: gc.Case, Final: gc.Final, Answer: graderText(gc), Workspace: workspace, Trajectory: trajectory.ToolCalls(tr), Usage: gc.Usage})
	if err != nil {
		return score, err
	}
	cctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	home, tmp, cleanup, err := util.NewIsolatedTemp("agore-eval-grader-")
	if err != nil {
		return score, fmt.Errorf("command grader: %w", err)
	}
	defer cleanup()
	cmd := exec.CommandContext(cctx, path, argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin = baseDir, util.BaseEnv(home, tmp), bytes.NewReader(payload)
	procgroup.Configure(cmd)
	stdout, stderr := procgroup.NewBuffer(4<<20), procgroup.NewBuffer(1<<20)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil {
		return score, fmt.Errorf("command grader failed to start: %w", err)
	}
	waitErr := cmd.Wait()
	procgroup.Cleanup(cmd)
	if cctx.Err() != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return score, fmt.Errorf("command grader timed out after %s", commandTimeout)
		}
		return score, fmt.Errorf("command grader canceled: %w", cctx.Err())
	}
	if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = strings.TrimSpace(stdout.String())
			}
			if msg == "" {
				msg = fmt.Sprintf("command exited with %d", ee.ExitCode())
			}
			score.Value, score.Label, score.Rationale = 0, "fail", truncate(msg, 500)
			return score, nil
		}
		return score, fmt.Errorf("command grader failed: %w", waitErr)
	}
	raw := bytes.TrimSpace([]byte(stdout.String()))
	if len(raw) == 0 || raw[0] != '{' {
		score.Value, score.Label, score.Rationale = 1, "pass", "command exited with 0"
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
	score.Value, score.Label = *resp.Value, resp.Label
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
	score.Rationale, score.Confidence = resp.Rationale, resp.Confidence
	if score.Confidence == 0 {
		score.Confidence = 1
	}
	return score, nil
}
func expectedArg(args map[string]any, argKey string, expected map[string]any, expectedKey string) (string, error) {
	if args != nil {
		if v, ok := args[argKey]; ok {
			s, isString := v.(string)
			if !isString {
				return "", fmt.Errorf("grader args.%s must be a string", argKey)
			}
			return s, nil
		}
	}
	v, ok := expected[expectedKey]
	if !ok {
		return "", fmt.Errorf("missing args.%s or expected.%s", argKey, expectedKey)
	}
	s, isString := v.(string)
	if !isString {
		return "", fmt.Errorf("expected.%s must be a string", expectedKey)
	}
	return s, nil
}
func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if v, ok := args[key]; ok {
		return fmt.Sprint(v)
	}
	return ""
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
	}
	return []string{fmt.Sprint(v)}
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
	}
	return 0
}
func argInt(args map[string]any, key string) int { return int(argFloat(args, key)) }
func argBool(args map[string]any, key string) bool {
	if args == nil {
		return false
	}
	switch v := args[key].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	}
	return false
}
