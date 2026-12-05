package report

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
)

// metricValues evaluates every metric definition over a result set.
func metricValues(specs []core.MetricSpec, results []core.Result) map[string]float64 {
	out := make(map[string]float64, len(specs))
	for _, spec := range specs {
		out[spec.Name] = metricValue(spec, results)
	}
	return out
}

func metricValue(spec core.MetricSpec, results []core.Result) float64 {
	switch spec.Type {
	case "rate":
		numerator := spec.Numerator
		if numerator == nil {
			f := spec.Filter
			numerator = &f
		}
		denominator := spec.Denominator
		if denominator == nil {
			denominator = &core.MetricFilter{}
		}
		num := countMatching(results, *numerator)
		den := countMatching(results, *denominator)
		if den == 0 {
			return 0
		}
		return float64(num) / float64(den)
	case "count":
		return float64(countMatching(results, spec.Filter))
	}

	var values []float64
	for _, r := range results {
		if !matchMetricFilter(r, spec.Filter) {
			continue
		}
		values = append(values, metricSourceValues(r, spec.Source, spec.Filter)...)
	}
	switch spec.Type {
	case "sum":
		var sum float64
		for _, v := range values {
			sum += v
		}
		return sum
	case "mean":
		return mean(values)
	case "min":
		if len(values) == 0 {
			return 0
		}
		min := values[0]
		for _, v := range values[1:] {
			if v < min {
				min = v
			}
		}
		return min
	case "max":
		if len(values) == 0 {
			return 0
		}
		max := values[0]
		for _, v := range values[1:] {
			if v > max {
				max = v
			}
		}
		return max
	case "median":
		return percentile(values, 50)
	case "percentile":
		return percentile(values, spec.Percentile)
	}
	return 0
}

func countMatching(results []core.Result, filter core.MetricFilter) int {
	var n int
	for _, r := range results {
		if matchMetricFilter(r, filter) {
			n++
		}
	}
	return n
}

func matchMetricFilter(r core.Result, f core.MetricFilter) bool {
	if f.Trial > 0 && r.Trial != f.Trial {
		return false
	}
	if f.Status != "" {
		status := string(r.Status)
		switch f.Status {
		case "all":
		case "scored":
			if r.Status == core.StatusSkipped || r.Status == core.StatusPending {
				return false
			}
		default:
			negate := strings.HasPrefix(f.Status, "!")
			want := strings.TrimPrefix(f.Status, "!")
			ok := status == want
			if negate {
				ok = !ok
			}
			if !ok {
				return false
			}
		}
	}
	if f.Scorer == "" && f.ScorerStatus == "" && f.Turn == 0 {
		return true
	}
	for _, score := range r.Scores {
		if f.Scorer != "" && score.GraderID != f.Scorer {
			continue
		}
		if f.Turn > 0 && score.Turn != f.Turn {
			continue
		}
		if f.ScorerStatus != "" && scoreStatus(score) != f.ScorerStatus {
			continue
		}
		return true
	}
	return false
}

func metricSourceValues(r core.Result, source string, filter core.MetricFilter) []float64 {
	switch source {
	case "score":
		return scoreValues(r, filter.Scorer, filter.Turn, filter.ScorerStatus)
	case "trial":
		return []float64{float64(r.Trial)}
	case "usage.cost_usd":
		return []float64{r.Usage.CostUSD}
	case "usage.latency_ms":
		return []float64{float64(r.Usage.LatencyMS)}
	case "usage.input_tokens":
		return []float64{float64(r.Usage.InputTokens)}
	case "usage.output_tokens":
		return []float64{float64(r.Usage.OutputTokens)}
	case "usage.steps":
		return []float64{float64(r.Usage.Steps)}
	}
	if strings.HasPrefix(source, "score.") {
		name := strings.TrimPrefix(source, "score.")
		name = strings.TrimSuffix(name, ".value")
		return scoreValues(r, name, filter.Turn, filter.ScorerStatus)
	}
	return nil
}

func scoreValues(r core.Result, name string, turn int, status string) []float64 {
	var out []float64
	for _, s := range r.Scores {
		if s.Status == "skipped" || s.Status == "pending" {
			continue
		}
		if name != "" && s.GraderID != name {
			continue
		}
		if turn > 0 && s.Turn != turn {
			continue
		}
		if status != "" && scoreStatus(s) != status {
			continue
		}
		out = append(out, s.Value)
	}
	return out
}

func scoreStatus(s core.Score) string {
	switch s.Status {
	case "error":
		return "error"
	case "skipped", "pending":
		return "skipped"
	}
	if s.Label == "pass" || (s.Label == "" && s.Value >= 0.5) {
		return "pass"
	}
	return "fail"
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if p <= 0 {
		return sorted[0]
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	rank := (p / 100) * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	weight := rank - float64(lo)
	return sorted[lo]*(1-weight) + sorted[hi]*weight
}

// MetricValue formats one metric value for Markdown, HTML and the terminal.
func MetricValue(spec core.MetricSpec, t Totals) string {
	v := t.Values[spec.Name]
	switch spec.Format {
	case "percent":
		return fmt.Sprintf("%.1f%%", v*100)
	case "usd":
		return fmt.Sprintf("$%.4f", v)
	case "ms":
		return fmt.Sprintf("%d ms", int64(math.Round(v)))
	case "integer":
		return fmt.Sprintf("%d", int64(math.Round(v)))
	case "raw":
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprintf("%.3f", v)
	}
}
