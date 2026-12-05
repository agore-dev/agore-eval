package ci

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/agore-dev/agore-eval/internal/report"
)

// Policy is the gate policy read from .agore/gate.yaml or --policy.
type Policy struct {
	Version int         `yaml:"version,omitempty"`
	Check   CheckConfig `yaml:"check,omitempty"`
	Rules   []Rule      `yaml:"rules"`
}

type CheckConfig struct {
	Name string `yaml:"name,omitempty"`
}

// Rule is one metric assertion. Value is a pointer so a missing value is
// distinguishable from the legitimate value 0. Cell optionally narrows the
// assertion to one matrix cell (exact label, or a label substring).
type Rule struct {
	Metric  string   `yaml:"metric"`
	Cell    string   `yaml:"cell,omitempty"`
	Op      string   `yaml:"op"`
	Value   *float64 `yaml:"value"`
	Level   string   `yaml:"level,omitempty"`
	Message string   `yaml:"message,omitempty"`
	Line    int      `yaml:"-"`
}

// Violation is a rule that did not hold for the observed totals.
type Violation struct {
	Rule   Rule
	Actual float64
}

// GateResult is the complete outcome of a policy evaluation.
type GateResult struct {
	Passed     bool        `json:"passed"`
	Conclusion string      `json:"conclusion"`
	Violations []Violation `json:"violations"`
}

// LoadPolicy reads and validates a gate policy.
func LoadPolicy(path string) (*Policy, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read policy: %w", err)
	}
	var p Policy
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("parse policy: %w", err)
	}
	if p.Version == 0 {
		p.Version = 1
	}
	if p.Version != 1 {
		return nil, fmt.Errorf("policy version %d is not supported", p.Version)
	}
	if len(p.Rules) == 0 {
		return nil, fmt.Errorf("policy has no rules")
	}
	if p.Check.Name == "" {
		p.Check.Name = "agore-eval gate"
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("parse policy lines: %w", err)
	}
	applyRuleLines(&p, &doc)
	for i := range p.Rules {
		rule := &p.Rules[i]
		rule.Metric = strings.TrimPrefix(strings.TrimSpace(rule.Metric), "total.")
		if rule.Metric == "" {
			return nil, fmt.Errorf("policy rule %d: metric is required", i+1)
		}
		if rule.Op == "" {
			return nil, fmt.Errorf("policy rule %d: op is required", i+1)
		}
		switch rule.Op {
		case ">=", ">", "<=", "<", "==", "!=":
		default:
			return nil, fmt.Errorf("policy rule %d: unsupported op %q", i+1, rule.Op)
		}
		if rule.Value == nil {
			return nil, fmt.Errorf("policy rule %d: value is required", i+1)
		}
		if rule.Level == "" {
			rule.Level = "error"
		}
		switch rule.Level {
		case "error", "warning":
		default:
			return nil, fmt.Errorf("policy rule %d: level must be error or warning", i+1)
		}
	}
	return &p, nil
}

func applyRuleLines(p *Policy, doc *yaml.Node) {
	if len(doc.Content) == 0 {
		return
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "rules" {
			continue
		}
		seq := root.Content[i+1]
		if seq.Kind != yaml.SequenceNode {
			return
		}
		for j, node := range seq.Content {
			if j >= len(p.Rules) {
				return
			}
			p.Rules[j].Line = node.Line
		}
		return
	}
}

// Evaluate checks every rule against the aggregate totals.
func Evaluate(p *Policy, totals report.Totals) (*GateResult, error) {
	return evaluateRules(p, func(rule Rule) (float64, bool) {
		return metricValue(rule.Metric, totals)
	})
}

// EvaluateSummary checks every rule against the full summary, so rules may
// filter by cell and use per-cell scorer means.
func EvaluateSummary(p *Policy, summary *report.Summary) (*GateResult, error) {
	return evaluateRules(p, func(rule Rule) (float64, bool) {
		return summaryMetricValue(rule, summary)
	})
}

func evaluateRules(p *Policy, resolve func(Rule) (float64, bool)) (*GateResult, error) {
	result := &GateResult{Passed: true, Conclusion: "success"}
	for _, rule := range p.Rules {
		got, ok := resolve(rule)
		if !ok {
			return nil, fmt.Errorf("metric %q is not present in the run summary", rule.Metric)
		}
		if compareThreshold(rule.Metric, got, rule.Op, *rule.Value) {
			continue
		}
		result.Passed = false
		result.Violations = append(result.Violations, Violation{Rule: rule, Actual: got})
		if rule.Level == "error" {
			result.Conclusion = "failure"
		} else if result.Conclusion != "failure" {
			result.Conclusion = "neutral"
		}
	}
	if len(result.Violations) == 0 {
		result.Conclusion = "success"
	}
	return result, nil
}

func summaryMetricValue(rule Rule, summary *report.Summary) (float64, bool) {
	if summary == nil {
		return 0, false
	}
	if rule.Cell == "" {
		if isScorerMetric(rule.Metric) {
			return averageScorerMetric(rule.Metric, summary.Cells)
		}
		return metricValue(rule.Metric, summary.Total)
	}
	cell := findCell(summary.Cells, rule.Cell)
	if cell == nil {
		return 0, false
	}
	return metricValue(rule.Metric, cell.Totals, cell.Scorers)
}

func findCell(cells []report.CellSummary, want string) *report.CellSummary {
	for i := range cells {
		if cells[i].CellLabel == want {
			return &cells[i]
		}
	}
	for i := range cells {
		if strings.Contains(cells[i].CellLabel, want) {
			return &cells[i]
		}
	}
	return nil
}

func isScorerMetric(name string) bool {
	_, ok := strings.CutPrefix(name, "scorer.")
	return ok
}

func averageScorerMetric(name string, cells []report.CellSummary) (float64, bool) {
	var sum float64
	var count int
	for _, cell := range cells {
		if got, ok := metricValue(name, cell.Totals, cell.Scorers); ok {
			sum += got
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}

// metricValue resolves a metric against totals and, when present, a scorer
// summary map for scorer.<id> metrics.
func metricValue(name string, t report.Totals, scorers ...map[string]report.ScorerSummary) (float64, bool) {
	name = strings.TrimPrefix(name, "total.")
	name = strings.TrimPrefix(name, "metrics.")
	if id, ok := strings.CutPrefix(name, "scorer."); ok {
		if len(scorers) > 0 {
			if ss, ok := scorers[0][id]; ok && ss.Count > 0 {
				return ss.Mean, true
			}
		}
		return 0, false
	}
	switch name {
	case "results":
		return float64(t.Results), true
	case "passed":
		return float64(t.Passed), true
	case "failed":
		return float64(t.Failed), true
	case "errors":
		return float64(t.Errors), true
	case "skipped":
		return float64(t.Skipped), true
	case "pass_rate":
		return t.PassRate, true
	case "pass@k", "pass_at_k":
		return t.PassAtK, true
	case "pass^k", "pass_hat_k":
		return t.PassHatK, true
	case "error_rate":
		return t.ErrorRate, true
	case "mean_score":
		return t.MeanScore, true
	case "cost_usd":
		return t.CostUSD, true
	case "latency_ms":
		return float64(t.LatencyMS), true
	}
	return 0, false
}

// compareThreshold applies the gate comparison. mean_score and scorer.<id>
// thresholds accept both the [0, 1] form and the 0-100 display form.
func compareThreshold(metric string, got float64, op string, want float64) bool {
	if isScoreMetric(metric) && want > 1.0 {
		return compare(got*100, op, want)
	}
	return compare(got, op, want)
}

func isScoreMetric(metric string) bool {
	metric = strings.TrimPrefix(metric, "total.")
	metric = strings.TrimPrefix(metric, "metrics.")
	return metric == "mean_score" || isScorerMetric(metric)
}

func compare(got float64, op string, want float64) bool {
	const epsilon = 1e-9
	switch op {
	case ">=":
		return got >= want
	case ">":
		return got > want
	case "<=":
		return got <= want
	case "<":
		return got < want
	case "==":
		return math.Abs(got-want) <= epsilon
	case "!=":
		return math.Abs(got-want) > epsilon
	}
	return false
}

// FormatValue renders a metric value for human-readable gate output.
func FormatValue(metric string, v float64) string {
	metric = strings.TrimPrefix(metric, "total.")
	switch {
	case strings.Contains(metric, "rate") || strings.HasPrefix(metric, "pass@") || strings.HasPrefix(metric, "pass^") || strings.HasPrefix(metric, "pass_"):
		return fmt.Sprintf("%.1f%%", v*100)
	case metric == "mean_score" || isScorerMetric(metric):
		return fmt.Sprintf("%.1f", v*100)
	case strings.Contains(metric, "cost") || strings.Contains(metric, "usd"):
		return fmt.Sprintf("$%.4f", v)
	case strings.Contains(metric, "latency") || strings.HasSuffix(metric, "_ms"):
		return fmt.Sprintf("%.0f ms", v)
	case strings.Contains(metric, "tokens") || metric == "trial" || metric == "results" ||
		metric == "passed" || metric == "failed" || metric == "errors" || metric == "skipped":
		return fmt.Sprintf("%.0f", v)
	default:
		return fmt.Sprintf("%.4g", v)
	}
}

// formatWant renders a threshold, keeping an already 0-100 score threshold in
// the display scale instead of multiplying it again.
func formatWant(metric string, want float64) string {
	if isScoreMetric(metric) && want > 1.0 {
		return fmt.Sprintf("%.1f", want)
	}
	return FormatValue(metric, want)
}

// Message returns the rule's message or a generated one.
func (v Violation) Message() string {
	if v.Rule.Message != "" {
		return v.Rule.Message
	}
	want := 0.0
	if v.Rule.Value != nil {
		want = *v.Rule.Value
	}
	return fmt.Sprintf("%s is %s, want %s %s", v.Rule.Metric, FormatValue(v.Rule.Metric, v.Actual), v.Rule.Op, formatWant(v.Rule.Metric, want))
}
