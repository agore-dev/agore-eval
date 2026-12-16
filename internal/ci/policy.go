package ci

import (
	"bytes"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/report"
	"gopkg.in/yaml.v3"
	"math"
	"os"
	"strconv"
	"strings"
)

type Policy struct {
	Version int         `yaml:"version,omitempty"`
	Check   CheckConfig `yaml:"check,omitempty"`
	Rules   []Rule      `yaml:"rules"`
}
type CheckConfig struct { Name string `yaml:"name,omitempty"` }
type Rule struct {
	Metric  string   `yaml:"metric"`
	Cell    string   `yaml:"cell,omitempty"`
	Op      string   `yaml:"op"`
	Value   *float64 `yaml:"value"`
	Level   string   `yaml:"level,omitempty"`
	Message string   `yaml:"message,omitempty"`
}

func (r *Rule) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode { return fmt.Errorf("policy rule must be a mapping") }
	allowed := map[string]bool{"metric": true, "cell": true, "op": true, "value": true, "level": true, "message": true}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		if !allowed[k] { return fmt.Errorf("line %d: field %s not found in policy rule", n.Content[i].Line, k) }
		switch k {
		case "metric":
			_ = v.Decode(&r.Metric)
		case "cell":
			_ = v.Decode(&r.Cell)
		case "op":
			_ = v.Decode(&r.Op)
		case "level":
			_ = v.Decode(&r.Level)
		case "message":
			_ = v.Decode(&r.Message)
		case "value":
			raw := strings.TrimSpace(v.Value)
			f, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
			if err != nil { return fmt.Errorf("invalid threshold %q", raw) }
			if strings.HasSuffix(raw, "%") { f /= 100 }
			r.Value = &f
		}
	}
	return nil
}

type Violation struct {
	Rule   Rule
	Actual float64
}
type GateResult struct {
	Passed     bool        `json:"passed"`
	Conclusion string      `json:"conclusion"`
	Violations []Violation `json:"violations"`
}

func LoadPolicy(path string) (*Policy, error) {
	b, err := os.ReadFile(path)
	if err != nil { return nil, fmt.Errorf("read policy: %w", err) }
	var p Policy
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil { return nil, fmt.Errorf("parse policy: %w", err) }
	if p.Version == 0 { p.Version = 1 }
	if p.Version != 1 { return nil, fmt.Errorf("policy version %d is not supported", p.Version) }
	if len(p.Rules) == 0 { return nil, fmt.Errorf("policy has no rules") }
	if p.Check.Name == "" { p.Check.Name = "agore-eval gate" }
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Metric = strings.TrimPrefix(strings.TrimSpace(r.Metric), "total.")
		if r.Metric == "" { return nil, fmt.Errorf("policy rule %d: metric is required", i+1) }
		switch r.Op {
		case ">=", ">", "<=", "<", "==", "!=":
		default:
			return nil, fmt.Errorf("policy rule %d: unsupported op %q", i+1, r.Op)
		}
		if r.Op == "" { return nil, fmt.Errorf("policy rule %d: op is required", i+1) }
		if r.Value == nil { return nil, fmt.Errorf("policy rule %d: value is required", i+1) }
		if isRatioMetric(r.Metric) && (*r.Value < 0 || *r.Value > 1) { return nil, fmt.Errorf("policy rule %d: %s threshold must be between 0 and 1 (or an explicit percentage string)", i+1, r.Metric) }
		if r.Level == "" { r.Level = "error" }
		if r.Level != "error" && r.Level != "warning" { return nil, fmt.Errorf("policy rule %d: level must be error or warning", i+1) }
	}
	return &p, nil
}
func Evaluate(p *Policy, totals report.Totals) (*GateResult, error) { return evaluateRules(p, func(rule Rule) (float64, bool) { return metricValue(rule.Metric, totals) }) }
func EvaluateSummary(p *Policy, summary *report.Summary) (*GateResult, error) { return evaluateRules(p, func(rule Rule) (float64, bool) { return summaryMetricValue(rule, summary) }) }
func evaluateRules(p *Policy, resolve func(Rule) (float64, bool)) (*GateResult, error) {
	res := &GateResult{Passed: true, Conclusion: "success"}
	for _, rule := range p.Rules {
		got, ok := resolve(rule)
		if !ok { return nil, fmt.Errorf("metric %q is not present in the run summary", rule.Metric) }
		if compare(got, rule.Op, *rule.Value) { continue }
		res.Passed = false
		res.Violations = append(res.Violations, Violation{Rule: rule, Actual: got})
		if rule.Level == "error" {
			res.Conclusion = "failure"
		} else if res.Conclusion != "failure" { res.Conclusion = "neutral" }
	}
	if len(res.Violations) == 0 { res.Conclusion = "success" }
	return res, nil
}
func summaryMetricValue(rule Rule, s *report.Summary) (float64, bool) {
	if s == nil { return 0, false }
	if rule.Cell == "" { return metricValue(rule.Metric, s.Total, s.Total.Scorers) }
	cell := findCell(s.Cells, rule.Cell)
	if cell == nil { return 0, false }
	return metricValue(rule.Metric, cell.Totals, cell.Scorers)
}
func findCell(cells []report.CellSummary, want string) *report.CellSummary {
	for i := range cells {
		if cells[i].CellLabel == want { return &cells[i] }
	}
	for i := range cells {
		if strings.Contains(cells[i].CellLabel, want) { return &cells[i] }
	}
	return nil
}
func metricValue(name string, t report.Totals, scorers ...map[string]report.ScorerSummary) (float64, bool) {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "total."), "metrics.")
	if id, ok := strings.CutPrefix(name, "scorer."); ok {
		if len(scorers) > 0 {
			if ss, ok := scorers[0][id]; ok && ss.Count > 0 { return ss.Mean, true }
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
func isRatioMetric(m string) bool {
	m = strings.TrimPrefix(strings.TrimPrefix(m, "total."), "metrics.")
	switch m {
	case "pass_rate", "pass@k", "pass_at_k", "pass^k", "pass_hat_k", "mean_score", "error_rate":
		return true
	}
	return strings.HasPrefix(m, "scorer.")
}
func compare(got float64, op string, want float64) bool {
	const eps = 1e-9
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
		return math.Abs(got-want) <= eps
	case "!=":
		return math.Abs(got-want) > eps
	}
	return false
}
func FormatValue(metric string, v float64) string {
	metric = strings.TrimPrefix(metric, "total.")
	switch {
	case strings.Contains(metric, "rate") || strings.HasPrefix(metric, "pass@") || strings.HasPrefix(metric, "pass^") || strings.HasPrefix(metric, "pass_"):
		return fmt.Sprintf("%.1f%%", v*100)
	case metric == "mean_score" || strings.HasPrefix(metric, "scorer."):
		return fmt.Sprintf("%.1f", v*100)
	case strings.Contains(metric, "cost") || strings.Contains(metric, "usd"):
		return fmt.Sprintf("$%.4f", v)
	case strings.Contains(metric, "latency") || strings.HasSuffix(metric, "_ms"):
		return fmt.Sprintf("%.0f ms", v)
	case strings.Contains(metric, "tokens") || metric == "trial" || metric == "results" || metric == "passed" || metric == "failed" || metric == "errors" || metric == "skipped":
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.4g", v)
}
func (v Violation) Message() string {
	if v.Rule.Message != "" { return v.Rule.Message }
	w := 0.0
	if v.Rule.Value != nil { w = *v.Rule.Value }
	return fmt.Sprintf("%s is %s, want %s %s", v.Rule.Metric, FormatValue(v.Rule.Metric, v.Actual), v.Rule.Op, FormatValue(v.Rule.Metric, w))
}
