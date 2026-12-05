package core

import (
	"fmt"
	"regexp"
	"strings"
)

// MetricSpec defines one report metric. Metrics are evaluated over the
// results of a cell (or the whole run) after scoring.
type MetricSpec struct {
	Name        string        `json:"name" yaml:"name"`
	Type        string        `json:"type" yaml:"type"`
	Source      string        `json:"source,omitempty" yaml:"source,omitempty"`
	Filter      MetricFilter  `json:"filter,omitempty" yaml:"filter,omitempty"`
	Numerator   *MetricFilter `json:"numerator,omitempty" yaml:"numerator,omitempty"`
	Denominator *MetricFilter `json:"denominator,omitempty" yaml:"denominator,omitempty"`
	Percentile  float64       `json:"percentile,omitempty" yaml:"percentile,omitempty"`
	Format      string        `json:"format,omitempty" yaml:"format,omitempty"`
}

// MetricFilter selects results and, optionally, one scorer within each result.
type MetricFilter struct {
	Status       string `json:"status,omitempty" yaml:"status,omitempty"`
	Trial        int    `json:"trial,omitempty" yaml:"trial,omitempty"`
	Scorer       string `json:"scorer,omitempty" yaml:"scorer,omitempty"`
	ScorerStatus string `json:"scorer_status,omitempty" yaml:"scorer_status,omitempty"`
	Turn         int    `json:"turn,omitempty" yaml:"turn,omitempty"`
}

func (f MetricFilter) IsZero() bool {
	return f.Status == "" && f.Trial == 0 && f.Scorer == "" && f.ScorerStatus == "" && f.Turn == 0
}

// DefaultMetrics returns the metrics used when a Benchmark omits `metrics`.
func DefaultMetrics() []MetricSpec {
	return []MetricSpec{
		{
			Name:        "pass_rate",
			Type:        "rate",
			Numerator:   &MetricFilter{Status: "passed"},
			Denominator: &MetricFilter{Status: "scored"},
			Format:      "percent",
		},
		{
			Name:   "mean_score",
			Type:   "mean",
			Source: "score",
			Filter: MetricFilter{Status: "scored"},
			Format: "number",
		},
		{
			Name:   "cost_usd",
			Type:   "sum",
			Source: "usage.cost_usd",
			Format: "usd",
		},
		{
			Name:   "latency_ms",
			Type:   "mean",
			Source: "usage.latency_ms",
			Format: "ms",
		},
	}
}

var (
	metricName  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	metricTypes = map[string]bool{
		"count":      true,
		"sum":        true,
		"mean":       true,
		"min":        true,
		"max":        true,
		"median":     true,
		"percentile": true,
		"rate":       true,
	}
	metricFormats = map[string]bool{
		"number":  true,
		"percent": true,
		"usd":     true,
		"ms":      true,
		"integer": true,
		"raw":     true,
	}
)

// ValidateMetricSpec checks one metric definition.
func ValidateMetricSpec(m MetricSpec) error {
	if !metricName.MatchString(m.Name) {
		return fmt.Errorf("metric name %q must match %s", m.Name, metricName)
	}
	if !metricTypes[m.Type] {
		return fmt.Errorf("metric %q: unsupported type %q (use count, sum, mean, min, max, median, percentile, or rate)", m.Name, m.Type)
	}
	if m.Format != "" && !metricFormats[m.Format] {
		return fmt.Errorf("metric %q: unsupported format %q (use number, percent, usd, ms, integer, or raw)", m.Name, m.Format)
	}
	if err := validateMetricFilter(m.Name, "filter", m.Filter); err != nil {
		return err
	}
	if m.Numerator != nil {
		if err := validateMetricFilter(m.Name, "numerator", *m.Numerator); err != nil {
			return err
		}
	}
	if m.Denominator != nil {
		if err := validateMetricFilter(m.Name, "denominator", *m.Denominator); err != nil {
			return err
		}
	}
	switch m.Type {
	case "rate":
		if m.Numerator == nil && m.Filter.IsZero() {
			return fmt.Errorf("metric %q: rate requires numerator or filter", m.Name)
		}
	case "count":
		// source is not used
	default:
		if m.Source == "" {
			return fmt.Errorf("metric %q: source is required for %s", m.Name, m.Type)
		}
		if !validMetricSource(m.Source) {
			return fmt.Errorf("metric %q: unsupported source %q (use score, score.<name>, usage.cost_usd, usage.latency_ms, usage.input_tokens, usage.output_tokens, usage.steps, or trial)", m.Name, m.Source)
		}
	}
	if m.Type == "percentile" && (m.Percentile <= 0 || m.Percentile > 100) {
		return fmt.Errorf("metric %q: percentile must be in (0, 100]", m.Name)
	}
	return nil
}

func validateMetricFilter(metric, field string, f MetricFilter) error {
	if f.Trial < 0 {
		return fmt.Errorf("metric %q: %s.trial cannot be negative", metric, field)
	}
	if f.Turn < 0 {
		return fmt.Errorf("metric %q: %s.turn cannot be negative", metric, field)
	}
	if f.Status != "" && !validMetricStatus(f.Status) {
		return fmt.Errorf("metric %q: %s.status %q is invalid", metric, field, f.Status)
	}
	switch f.ScorerStatus {
	case "", "pass", "fail", "error", "skipped":
	default:
		return fmt.Errorf("metric %q: %s.scorer_status %q is invalid", metric, field, f.ScorerStatus)
	}
	return nil
}

func validMetricStatus(s string) bool {
	s = strings.TrimPrefix(s, "!")
	switch s {
	case "all", "scored", "passed", "failed", "error", "skipped", "pending", "running":
		return true
	}
	return false
}

func validMetricSource(s string) bool {
	if s == "score" || s == "trial" {
		return true
	}
	if strings.HasPrefix(s, "score.") {
		name := strings.TrimPrefix(s, "score.")
		name = strings.TrimSuffix(name, ".value")
		return name != ""
	}
	switch s {
	case "usage.cost_usd", "usage.latency_ms", "usage.input_tokens", "usage.output_tokens", "usage.steps":
		return true
	}
	return false
}
