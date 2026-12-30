package report

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const SummarySchema = "agore-eval.summary/v1"

type Summary struct {
	Run         core.Run                    `json:"run"`
	Schema      string                      `json:"schema,omitempty"`
	GeneratedAt time.Time                   `json:"generated_at"`
	Metrics     []string                    `json:"metrics"`
	Total       Totals                      `json:"total"`
	Cells       []CellSummary               `json:"cells"`
	Comparisons []Comparison                `json:"comparisons,omitempty"`
	Results     []core.Result               `json:"-"`
	Sessions    map[string]*session.Session `json:"-"`
	records     *recordCache
}

type recordCache struct {
	mu        sync.Mutex
	bySession map[*session.Session][]session.Record
}

func (s *Summary) recordsFor(sess *session.Session) []session.Record {
	if s == nil || sess == nil {
		return nil
	}
	if s.records == nil {
		s.records = &recordCache{bySession: map[*session.Session][]session.Record{}}
	}
	c := s.records
	c.mu.Lock()
	defer c.mu.Unlock()
	if recs, ok := c.bySession[sess]; ok {
		return recs
	}
	recs, err := sess.Records()
	if err != nil {
		return nil
	}
	if c.bySession == nil {
		c.bySession = map[*session.Session][]session.Record{}
	}
	c.bySession[sess] = recs
	return recs
}

type CacheTotals struct {
	RolloutsHit    int     `json:"rollouts_hit"`
	RolloutsTotal  int     `json:"rollouts_total"`
	ScoresHit      int     `json:"scores_hit"`
	SavedCostUSD   float64 `json:"saved_cost_usd"`
	SavedLatencyMS int64   `json:"saved_latency_ms"`
}

type Totals struct {
	Results, Passed, Failed, Errors, Skipped int
	PassRate, PassAtK, PassHatK, ErrorRate   float64
	MeanScore, CostUSD                       float64
	LatencyMS                                int64
	Scorers                                  map[string]ScorerSummary `json:"scorers,omitempty"`
	Cache                                    CacheTotals              `json:"cache"`
}

func (t Totals) MarshalJSON() ([]byte, error) {
	type plain Totals
	return json.Marshal(struct {
		Results   int                      `json:"results"`
		Passed    int                      `json:"passed"`
		Failed    int                      `json:"failed"`
		Errors    int                      `json:"errors"`
		Skipped   int                      `json:"skipped"`
		PassRate  float64                  `json:"pass_rate"`
		PassAtK   float64                  `json:"pass_at_k"`
		PassHatK  float64                  `json:"pass_hat_k"`
		ErrorRate float64                  `json:"error_rate"`
		MeanScore float64                  `json:"mean_score"`
		CostUSD   float64                  `json:"cost_usd"`
		LatencyMS int64                    `json:"latency_ms"`
		Scorers   map[string]ScorerSummary `json:"scorers,omitempty"`
		Cache     CacheTotals              `json:"cache"`
	}{t.Results, t.Passed, t.Failed, t.Errors, t.Skipped, t.PassRate, t.PassAtK, t.PassHatK, t.ErrorRate, t.MeanScore, t.CostUSD, t.LatencyMS, t.Scorers, t.Cache})
}
func (t *Totals) UnmarshalJSON(b []byte) error {
	type plain struct {
		Results   int                      `json:"results"`
		Passed    int                      `json:"passed"`
		Failed    int                      `json:"failed"`
		Errors    int                      `json:"errors"`
		Skipped   int                      `json:"skipped"`
		PassRate  float64                  `json:"pass_rate"`
		PassAtK   float64                  `json:"pass_at_k"`
		PassHatK  float64                  `json:"pass_hat_k"`
		ErrorRate float64                  `json:"error_rate"`
		MeanScore float64                  `json:"mean_score"`
		CostUSD   float64                  `json:"cost_usd"`
		LatencyMS int64                    `json:"latency_ms"`
		Scorers   map[string]ScorerSummary `json:"scorers,omitempty"`
		Cache     CacheTotals              `json:"cache"`
	}
	var v plain
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*t = Totals{Results: v.Results, Passed: v.Passed, Failed: v.Failed, Errors: v.Errors, Skipped: v.Skipped, PassRate: v.PassRate,
		PassAtK: v.PassAtK, PassHatK: v.PassHatK, ErrorRate: v.ErrorRate, MeanScore: v.MeanScore, CostUSD: v.CostUSD, LatencyMS: v.LatencyMS, Scorers: v.Scorers, Cache: v.Cache}
	return nil
}

type CellSummary struct {
	Cell      core.Cell                `json:"cell"`
	Totals    Totals                   `json:"totals"`
	Scorers   map[string]ScorerSummary `json:"scorers,omitempty"`
	CellLabel string                   `json:"label"`
}
type ScorerSummary struct {
	Count    int     `json:"count"`
	Errors   int     `json:"errors"`
	Passed   int     `json:"passed"`
	Mean     float64 `json:"mean"`
	PassRate float64 `json:"pass_rate"`
}

// Comparison pairs a skill=none baseline Cell with a skill-enabled candidate
// Cell sharing the same (agent, model, mcp) tuple.
type Comparison struct {
	Baseline            string    `json:"baseline"`
	BaselineCell        core.Cell `json:"baseline_cell"`
	Candidate           string    `json:"candidate"`
	CandidateCell       core.Cell `json:"candidate_cell"`
	Skill               string    `json:"skill"`
	BaselinePassRate    float64   `json:"baseline_pass_rate"`
	CandidatePassRate   float64   `json:"candidate_pass_rate"`
	DeltaPassRate       float64   `json:"delta_pass_rate"`
	BaselineMeanScore   float64   `json:"baseline_mean_score"`
	CandidateMeanScore  float64   `json:"candidate_mean_score"`
	DeltaMeanScore      float64   `json:"delta_mean_score"`
	BaselineCostUSD     float64   `json:"baseline_cost_usd"`
	CandidateCostUSD    float64   `json:"candidate_cost_usd"`
	DeltaCostUSD        float64   `json:"delta_cost_usd"`
	BaselineLatencyMS   int64     `json:"baseline_latency_ms"`
	CandidateLatencyMS  int64     `json:"candidate_latency_ms"`
	DeltaLatencyMS      int64     `json:"delta_latency_ms"`
	SkillActivationRate *float64  `json:"skill_activation_rate,omitempty"`
}

func Build(run *core.Run, results []core.Result) *Summary {
	metrics := run.Metrics
	if len(metrics) == 0 {
		metrics = []string{"pass_rate", "mean_score", "cost_usd", "latency_ms"}
	}
	s := &Summary{Schema: SummarySchema, Run: *run, GeneratedAt: time.Now().UTC(), Metrics: append([]string(nil), metrics...),
		Results: append([]core.Result(nil), results...), Sessions: map[string]*session.Session{}}
	core.SortResults(s.Results)
	groups := map[string][]core.Result{}
	var order []string
	for _, r := range results {
		l := r.Cell.Label()
		if _, ok := groups[l]; !ok {
			order = append(order, l)
		}
		groups[l] = append(groups[l], r)
	}
	sort.Strings(order)
	for _, l := range order {
		cs := CellSummary{Cell: groups[l][0].Cell, CellLabel: l, Scorers: map[string]ScorerSummary{}}
		cs.Totals = aggregate(groups[l], cs.Scorers)
		s.Cells = append(s.Cells, cs)
	}
	all := map[string]ScorerSummary{}
	s.Total = aggregate(results, all)
	s.RefreshComparisons()
	return s
}

// RefreshComparisons recomputes A/B lift comparisons. Call it again after
// attaching Sessions so SkillActivationRate reflects session trajectories.
func (s *Summary) RefreshComparisons() {
	if s == nil {
		return
	}
	type key struct{ agent, model, mcp string }
	norm := func(v string) string {
		v = strings.TrimSpace(v)
		if v == "none" {
			return ""
		}
		return v
	}
	cellKey := func(c core.Cell) key { return key{norm(c.Agent), norm(c.Model), norm(c.MCP)} }
	baselines := map[key]*CellSummary{}
	for i := range s.Cells {
		c := &s.Cells[i]
		if norm(c.Cell.Skill) != "" {
			continue
		}
		k := cellKey(c.Cell)
		if baselines[k] == nil {
			baselines[k] = c
		}
	}
	var out []Comparison
	for i := range s.Cells {
		cand := &s.Cells[i]
		skill := strings.TrimSpace(cand.Cell.Skill)
		if skill == "" || skill == "none" {
			continue
		}
		base := baselines[cellKey(cand.Cell)]
		if base == nil {
			continue
		}
		out = append(out, Comparison{
			Baseline: base.CellLabel, BaselineCell: base.Cell,
			Candidate: cand.CellLabel, CandidateCell: cand.Cell, Skill: skill,
			BaselinePassRate: base.Totals.PassRate, CandidatePassRate: cand.Totals.PassRate,
			DeltaPassRate:     cand.Totals.PassRate - base.Totals.PassRate,
			BaselineMeanScore: base.Totals.MeanScore, CandidateMeanScore: cand.Totals.MeanScore,
			DeltaMeanScore:  cand.Totals.MeanScore - base.Totals.MeanScore,
			BaselineCostUSD: base.Totals.CostUSD, CandidateCostUSD: cand.Totals.CostUSD,
			DeltaCostUSD:      cand.Totals.CostUSD - base.Totals.CostUSD,
			BaselineLatencyMS: base.Totals.LatencyMS, CandidateLatencyMS: cand.Totals.LatencyMS,
			DeltaLatencyMS:      cand.Totals.LatencyMS - base.Totals.LatencyMS,
			SkillActivationRate: s.skillActivationRate(cand.CellLabel),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Candidate != out[j].Candidate {
			return out[i].Candidate < out[j].Candidate
		}
		return out[i].Skill < out[j].Skill
	})
	s.Comparisons = out
}

func (s *Summary) skillActivationRate(cellLabel string) *float64 {
	total, withSession, activated := 0, 0, 0
	for _, r := range s.Results {
		if r.Cell.Label() != cellLabel {
			continue
		}
		total++
		sess := s.Sessions[r.SessionID]
		if sess == nil {
			continue
		}
		withSession++
		if records := s.recordsFor(sess); resultActivatedSkillRecords(records) {
			activated++
		}
	}
	if total == 0 || withSession == 0 {
		return nil
	}
	rate := float64(activated) / float64(total)
	return &rate
}

func resultActivatedSkillRecords(records []session.Record) bool {
	for _, rec := range records {
		if rec.Type != session.TypeToolCall || rec.Attrs == nil {
			continue
		}
		if fmt.Sprint(rec.Attrs["gen_ai.tool.name"]) == "load_skill" {
			return true
		}
		if v, ok := rec.Attrs["gen_ai.skill.name"]; ok && fmt.Sprint(v) != "" {
			return true
		}
	}
	return false
}

func resultActivatedSkill(sess *session.Session) bool {
	if sess == nil {
		return false
	}
	records, err := sess.Records()
	if err != nil {
		return false
	}
	return resultActivatedSkillRecords(records)
}

// safeSessionPath validates that rel stays inside runDir and contains no
// symlinks along the session directory or its core files.
func safeSessionPath(runDir, rel string) (string, bool) {
	if rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", false
		}
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", false
	}
	rootAbs, err := filepath.Abs(runDir)
	if err != nil {
		return "", false
	}
	full := filepath.Join(rootAbs, clean)
	sub, err := filepath.Rel(rootAbs, full)
	if err != nil || sub == ".." || strings.HasPrefix(sub, ".."+string(filepath.Separator)) || filepath.IsAbs(sub) {
		return "", false
	}
	cur := rootAbs
	for _, part := range strings.Split(sub, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return "", false
		}
	}
	for _, name := range []string{"manifest.json", "session.jsonl"} {
		if info, err := os.Lstat(filepath.Join(full, name)); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", false
		}
	}
	return full, true
}

// LoadSessions reads every session referenced by results under runDir.
func LoadSessions(runDir string, results []core.Result) map[string]*session.Session {
	out := make(map[string]*session.Session, len(results))
	loaded := map[string]*session.Session{}
	for _, res := range results {
		if res.SessionPath == "" || res.SessionID == "" {
			continue
		}
		p, ok := safeSessionPath(runDir, res.SessionPath)
		if !ok {
			continue
		}
		if sess := loaded[p]; sess != nil {
			out[res.SessionID] = sess
			continue
		}
		sess, err := session.Read(p)
		if err != nil {
			continue
		}
		_ = sess.Close()
		loaded[p] = sess
		out[res.SessionID] = sess
	}
	return out
}
func aggregate(results []core.Result, scorers map[string]ScorerSummary) Totals {
	var t Totals
	var scoreSum, latencySum float64
	var scoreCount int
	type ct struct{ total, passed int }
	byGroup := map[string]*ct{}
	maxTrial := 0
	for _, r := range results {
		t.Results++
		if r.Trial > maxTrial {
			maxTrial = r.Trial
		}
		switch r.Status {
		case core.StatusPassed:
			t.Passed++
		case core.StatusFailed:
			t.Failed++
		case core.StatusError:
			t.Errors++
		case core.StatusSkipped:
			t.Skipped++
		}
		if r.Status != core.StatusSkipped {
			k := r.Cell.Label() + "\x00" + r.CaseID
			c := byGroup[k]
			if c == nil {
				c = &ct{}
				byGroup[k] = c
			}
			c.total++
			if r.Status == core.StatusPassed {
				c.passed++
			}
		}
		t.CostUSD += r.Usage.CostUSD
		latencySum += float64(r.Usage.LatencyMS)
		t.Cache.RolloutsTotal++
		if r.Cache != nil {
			if r.Cache.RolloutHit {
				t.Cache.RolloutsHit++
			}
			if r.Cache.ScoredCached {
				t.Cache.ScoresHit++
			}
			t.Cache.SavedCostUSD += r.Cache.SavedCostUSD
			t.Cache.SavedLatencyMS += r.Cache.SavedLatencyMS
		}
		for _, s := range r.Scores {
			if s.Status == "skipped" || s.Status == "pending" {
				continue
			}
			scoreSum += s.Value
			scoreCount++
			if scorers != nil {
				ss := scorers[s.GraderID]
				ss.Count++
				ss.Mean += s.Value
				if s.Status == "error" {
					ss.Errors++
				}
				if s.Label == "pass" || (s.Label == "" && s.Value >= 0.5) {
					ss.Passed++
				}
				scorers[s.GraderID] = ss
			}
		}
	}
	if scored := t.Results - t.Skipped; scored > 0 {
		t.PassRate = float64(t.Passed) / float64(scored)
	}
	if len(byGroup) > 0 {
		k := maxTrial
		if k < 1 {
			k = 1
		}
		var atK, hatK float64
		for _, c := range byGroup {
			kk := k
			if kk > c.total {
				kk = c.total
			}
			if kk < 1 {
				continue
			}
			d := comb(c.total, kk)
			atK += 1 - comb(c.total-c.passed, kk)/d
			hatK += comb(c.passed, kk) / d
		}
		g := float64(len(byGroup))
		t.PassAtK, t.PassHatK = atK/g, hatK/g
	}
	if t.Results > 0 {
		t.ErrorRate = float64(t.Errors) / float64(t.Results)
		t.LatencyMS = int64(latencySum) / int64(t.Results)
	}
	if scoreCount > 0 {
		t.MeanScore = scoreSum / float64(scoreCount)
	}
	if scorers != nil {
		for n, ss := range scorers {
			if ss.Count > 0 {
				ss.Mean /= float64(ss.Count)
				ss.PassRate = float64(ss.Passed) / float64(ss.Count)
			}
			scorers[n] = ss
		}
	}
	t.Scorers = scorers
	return t
}
func comb(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}
func MetricValue(metric string, value any) string {
	t, sc := metricTotals(value)
	switch metric {
	case "pass_rate":
		return fmt.Sprintf("%.1f%%", t.PassRate*100)
	case "pass@k", "pass_at_k":
		return fmt.Sprintf("%.1f%%", t.PassAtK*100)
	case "pass^k", "pass_hat_k":
		return fmt.Sprintf("%.1f%%", t.PassHatK*100)
	case "mean_score":
		return fmt.Sprintf("%.1f", t.MeanScore*100)
	case "cost_usd":
		return fmt.Sprintf("$%.4f", t.CostUSD)
	case "latency_ms":
		return fmt.Sprintf("%d ms", t.LatencyMS)
	case "error_rate":
		return fmt.Sprintf("%.1f%%", t.ErrorRate*100)
	case "total":
		return fmt.Sprint(t.Results)
	case "passed":
		return fmt.Sprint(t.Passed)
	case "failed":
		return fmt.Sprint(t.Failed)
	case "errors":
		return fmt.Sprint(t.Errors)
	case "skipped":
		return fmt.Sprint(t.Skipped)
	}
	if id, ok := strings.CutPrefix(metric, "scorer."); ok {
		if ss, ok := sc[id]; ok && ss.Count > 0 {
			return fmt.Sprintf("%.1f", ss.Mean*100)
		}
		return "-"
	}
	return ""
}
func CellMetricValue(metric string, cs CellSummary) string { return MetricValue(metric, cs) }
func metricTotals(v any) (Totals, map[string]ScorerSummary) {
	switch x := v.(type) {
	case Totals:
		return x, nil
	case *Totals:
		if x != nil {
			return *x, nil
		}
	case CellSummary:
		return x.Totals, x.Scorers
	case *CellSummary:
		if x != nil {
			return x.Totals, x.Scorers
		}
	case Summary:
		return x.Total, x.Total.Scorers
	case *Summary:
		if x != nil {
			return x.Total, x.Total.Scorers
		}
	}
	return Totals{}, nil
}
func Markdown(s *Summary) []byte        { return markdown(s, true) }
func MarkdownSummary(s *Summary) []byte { return markdown(s, false) }
func markdown(s *Summary, details bool) []byte {
	var b strings.Builder
	title := mdEscape(firstLine(s.Run.Evaluation))
	if title == "" {
		title = "Evaluation report"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if s.Run.Description != "" {
		fmt.Fprintf(&b, "%s\n\n", mdEscape(s.Run.Description))
	}
	b.WriteString("## Overview\n\n")
	fmt.Fprintf(&b, "- **Run:** `%s`\n", s.Run.ID)
	if len(s.Run.Cells) > 0 && s.Run.Cells[0].Benchmark != "" {
		fmt.Fprintf(&b, "- **Benchmark:** %s\n", s.Run.Cells[0].Benchmark)
	}
	fmt.Fprintf(&b, "- **Started:** %s\n", s.Run.StartedAt.Format(time.RFC3339))
	if s.Run.FinishedAt != nil {
		fmt.Fprintf(&b, "- **Finished:** %s\n", s.Run.FinishedAt.Format(time.RFC3339))
	}
	fmt.Fprintf(&b, "- **Duration:** %s\n", durationText(s.Run))
	if s.Run.Version != "" {
		fmt.Fprintf(&b, "- **Version:** %s\n", s.Run.Version)
	}
	if s.Run.Source != "" {
		fmt.Fprintf(&b, "- **Definition:** `%s`\n", s.Run.Source)
	}
	fmt.Fprintf(&b, "- **Evaluations:** %d\n- **Trials:** %d\n- **Results:** %d\n- **Config hash:** `%s`\n- **Generated:** %s\n",
		len(s.Cells), s.Run.Trials, s.Total.Results, s.Run.ConfigHash, s.GeneratedAt.Format(time.RFC3339))
	fmt.Fprintf(&b, "- **%s**\n\n", CacheText(s.Total))
	b.WriteString("## Summary\n\n| Metric |")
	for _, c := range s.Cells {
		fmt.Fprintf(&b, " %s |", mdCell(c.CellLabel))
	}
	b.WriteString(" Total |\n|---|")
	for range s.Cells {
		b.WriteString("---|")
	}
	b.WriteString("---|\n")
	row := func(label string, f func(Totals) string) {
		fmt.Fprintf(&b, "| %s |", label)
		for _, c := range s.Cells {
			fmt.Fprintf(&b, " %s |", f(c.Totals))
		}
		fmt.Fprintf(&b, " %s |\n", f(s.Total))
	}
	row("Results", func(t Totals) string { return fmt.Sprint(t.Results) })
	row("Passed", func(t Totals) string { return fmt.Sprint(t.Passed) })
	row("Failed", func(t Totals) string { return fmt.Sprint(t.Failed) })
	row("Errors", func(t Totals) string { return fmt.Sprint(t.Errors) })
	row("Skipped", func(t Totals) string { return fmt.Sprint(t.Skipped) })
	for _, m := range s.Metrics {
		metric := m
		fmt.Fprintf(&b, "| %s |", metric)
		for _, c := range s.Cells {
			fmt.Fprintf(&b, " %s |", CellMetricValue(metric, c))
		}
		fmt.Fprintf(&b, " %s |\n", MetricValue(metric, s))
	}
	b.WriteString("\n")
	if len(s.Comparisons) > 0 {
		b.WriteString("## Skill Lift (vs Baseline)\n\n")
		b.WriteString("| Skill | Baseline | With Skill | Pass rate | Mean score | Cost | Latency | Skill activation |\n")
		b.WriteString("|---|---|---|---|---|---|---|---|\n")
		for _, c := range s.Comparisons {
			activation := "-"
			if c.SkillActivationRate != nil {
				activation = fmt.Sprintf("%.1f%%", *c.SkillActivationRate*100)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
				mdCell(c.Skill), mdCell(c.Baseline), mdCell(c.Candidate),
				comparisonPctCell(c.BaselinePassRate, c.CandidatePassRate, c.DeltaPassRate),
				comparisonScoreCell(c.BaselineMeanScore, c.CandidateMeanScore, c.DeltaMeanScore),
				comparisonCostCell(c.BaselineCostUSD, c.CandidateCostUSD, c.DeltaCostUSD),
				comparisonLatencyCell(c.BaselineLatencyMS, c.CandidateLatencyMS, c.DeltaLatencyMS),
				activation)
		}
		b.WriteString("\n")
	}
	if hasScorers(s) {
		b.WriteString("## Scorers\n\n| Evaluation | Scorer | Count | Mean | Pass rate | Errors |\n|---|---|---|---|---|---|\n")
		for _, c := range s.Cells {
			var names []string
			for n := range c.Scorers {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				ss := c.Scorers[n]
				fmt.Fprintf(&b, "| %s | %s | %d | %.1f | %.1f%% | %d |\n", mdCell(c.CellLabel), mdCell(n), ss.Count, ss.Mean*100, ss.PassRate*100, ss.Errors)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("## Case Matrix\n\n")
	if len(s.Results) == 0 || len(s.Cells) == 0 {
		b.WriteString("_No results._\n\n")
	} else {
		type stat struct {
			trials, passed, errors, scored int
			score                          float64
		}
		matrix := map[string]map[string]*stat{}
		casesSet := map[string]bool{}
		for _, r := range s.Results {
			casesSet[r.CaseID] = true
			l := r.Cell.Label()
			if matrix[r.CaseID] == nil {
				matrix[r.CaseID] = map[string]*stat{}
			}
			if matrix[r.CaseID][l] == nil {
				matrix[r.CaseID][l] = &stat{}
			}
			st := matrix[r.CaseID][l]
			st.trials++
			if r.Status == core.StatusPassed {
				st.passed++
			}
			if r.Status == core.StatusError {
				st.errors++
			}
			if v, ok := resultScore(r); ok {
				st.score += v
				st.scored++
			}
		}
		var cases []string
		for c := range casesSet {
			cases = append(cases, c)
		}
		sort.Strings(cases)
		b.WriteString("| Case |")
		for _, c := range s.Cells {
			fmt.Fprintf(&b, " %s |", mdCell(c.CellLabel))
		}
		b.WriteString("\n|---|")
		for range s.Cells {
			b.WriteString("---|")
		}
		b.WriteString("\n")
		for _, id := range cases {
			fmt.Fprintf(&b, "| %s |", mdCell(id))
			for _, c := range s.Cells {
				val := "-"
				if st := matrix[id][c.CellLabel]; st != nil {
					switch {
					case st.errors > 0 && st.passed == 0 && st.scored == 0:
						val = "error"
					case st.scored > 0:
						mean := st.score / float64(st.scored)
						if st.trials <= 1 {
							if st.errors > 0 {
								val = "error"
							} else {
								val = fmt.Sprintf("%.1f", mean*100)
							}
						} else {
							val = fmt.Sprintf("%.1f (%d/%d", mean*100, st.passed, st.trials)
							if st.errors > 0 {
								val += fmt.Sprintf(", %d err", st.errors)
							}
							val += ")"
						}
					}
				}
				fmt.Fprintf(&b, " %s |", mdCell(val))
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	var failed []core.Result
	for _, r := range s.Results {
		if r.Status == core.StatusFailed || r.Status == core.StatusError {
			failed = append(failed, r)
		}
	}
	if len(failed) > 0 {
		b.WriteString("## Failures\n\n| Case | Evaluation | Trial | Status | Detail |\n|---|---|---|---|---|\n")
		for _, r := range failed {
			d := r.Error
			if d == "" {
				for _, sc := range r.Scores {
					if sc.Rationale != "" {
						d = sc.Rationale
						break
					}
				}
			}
			d = firstLine(d)
			if len(d) > 180 {
				d = d[:180] + "…"
			}
			d = mdCell(d)
			fmt.Fprintf(&b, "| %s | %s | %d | %s | %s |\n", mdCell(r.CaseID), mdCell(r.Cell.Label()), r.Trial, r.Status, d)
		}
		b.WriteString("\n")
	}
	if !details {
		return []byte(b.String())
	}
	b.WriteString("## Details\n\n")
	for _, r := range s.Results {
		fmt.Fprintf(&b, "### %s · trial %d\n\n- **Evaluation:** `%s`\n- **Status:** `%s`\n", mdCell(r.CaseID), r.Trial, mdCell(r.Cell.Label()), r.Status)
		if v, ok := resultScore(r); ok {
			fmt.Fprintf(&b, "- **Score:** %.1f\n", v*100)
		}
		fmt.Fprintf(&b, "- **Usage:** %s\n\n", usageText(r.Usage))
		if r.Error != "" {
			writeCodeBlock(&b, "Error", r.Error)
		}
		writeCodeBlock(&b, "Input", r.Input)
		writeCodeBlock(&b, "Final", r.Final)
		if r.Answer != "" && r.Answer != r.Final {
			writeCodeBlock(&b, "Answer", r.Answer)
		}
		if len(r.Scores) > 0 {
			b.WriteString("**Scores**\n\n| Scorer | Kind | Dimension | Value | Label | Status |\n|---|---|---|---|---|---|\n")
			for _, sc := range r.Scores {
				fmt.Fprintf(&b, "| %s | %s | %s | %.1f | %s | %s |\n", mdCell(sc.GraderID), mdCell(sc.Kind), mdCell(sc.Dimension), sc.Value*100, mdCell(sc.Label), mdCell(sc.Status))
			}
			b.WriteString("\n**Rationales**\n\n")
			for _, sc := range r.Scores {
				if sc.Rationale != "" {
					fmt.Fprintf(&b, "- **%s**: %s\n", mdCell(sc.GraderID), mdCell(sc.Rationale))
				}
			}
			b.WriteString("\n")
		}
		if r.SessionPath != "" {
			fmt.Fprintf(&b, "- **Session:** `%s`\n\n", mdCell(r.SessionPath))
		}
		sess := s.Sessions[r.SessionID]
		var records []session.Record
		if sess != nil {
			records = s.recordsFor(sess)
		}
		if turns := TurnsFromRecords(records, sess); len(turns) > 1 {
			b.WriteString("**Turns**\n\n| # | Input | Final |\n|---|---|---|\n")
			for _, t := range turns {
				fmt.Fprintf(&b, "| %d | %s | %s |\n", t.Index, mdCell(firstLine(t.Input)), mdCell(firstLine(t.Final)))
			}
			b.WriteString("\n")
		}
		if calls := trajectory.ToolCalls(trajectory.Build(records)); len(calls) > 0 {
			b.WriteString("**Trajectory**\n\n| # | Turn | Tool | Status | Args |\n|---|---|---|---|---|\n")
			for i, c := range calls {
				fmt.Fprintf(&b, "| %d | %d | %s | %s | %s |\n", i+1, c.Turn, mdCell(c.Name), mdCell(c.Status), mdCell(compactArgs(c.Args)))
			}
			b.WriteString("\n")
		}
		if len(r.Artifacts) > 0 {
			b.WriteString("**Artifacts**\n\n")
			for _, a := range r.Artifacts {
				fmt.Fprintf(&b, "- `%s` · %s\n", mdCell(a.Path), mdCell(a.Kind))
			}
			b.WriteString("\n")
		}
	}
	return []byte(b.String())
}

type Turn struct {
	Index int    `json:"index"`
	Input string `json:"input"`
	Final string `json:"final"`
}

func TurnsFromRecords(records []session.Record, sess *session.Session) []Turn {
	var out []Turn
	idxByTurn := map[int]int{}
	for _, rec := range records {
		if rec.Type != session.TypeMessage {
			continue
		}
		role := fmt.Sprint(rec.Attrs[session.AttrMessageRole])
		if role == "user" {
			idxByTurn[rec.Turn] = len(out)
			out = append(out, Turn{Index: rec.Turn})
		}
		idx, ok := idxByTurn[rec.Turn]
		if !ok {
			continue
		}
		text := ""
		if rec.Payload != "" && sess != nil {
			if b, err := sess.Payloads.Get(rec.Payload); err == nil {
				text = string(b)
			}
		}
		if role == "assistant" {
			out[idx].Final = text
		} else if role == "user" {
			out[idx].Input = text
		}
	}
	return out
}
func resultScore(r core.Result) (float64, bool) {
	var sum float64
	var n int
	for _, s := range r.Scores {
		if s.Status == "skipped" || s.Status == "pending" {
			continue
		}
		sum += s.Value
		n++
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}
func usageText(u core.Usage) string {
	var p []string
	if u.InputTokens > 0 || u.OutputTokens > 0 {
		p = append(p, fmt.Sprintf("%d input tokens, %d output tokens", u.InputTokens, u.OutputTokens))
	}
	if u.CostUSD > 0 {
		p = append(p, fmt.Sprintf("$%.4f", u.CostUSD))
	}
	if u.Steps > 0 {
		p = append(p, fmt.Sprintf("%d steps", u.Steps))
	}
	if u.LatencyMS > 0 {
		p = append(p, fmt.Sprintf("%d ms", u.LatencyMS))
	}
	if len(p) == 0 {
		return "n/a"
	}
	return strings.Join(p, " · ")
}
func comparisonPctCell(base, cand, delta float64) string {
	return fmt.Sprintf("%.1f%% → %.1f%% (%+.1f%%)", base*100, cand*100, delta*100)
}
func comparisonScoreCell(base, cand, delta float64) string {
	return fmt.Sprintf("%.1f → %.1f (%+.1f)", base*100, cand*100, delta*100)
}
func comparisonCostCell(base, cand, delta float64) string {
	sign, abs := "+", delta
	if delta < 0 {
		sign, abs = "-", -delta
	}
	return fmt.Sprintf("$%.4f → $%.4f (%s$%.4f)", base, cand, sign, abs)
}
func comparisonLatencyCell(base, cand, delta int64) string {
	return fmt.Sprintf("%d ms → %d ms (%+d ms)", base, cand, delta)
}

// CacheText renders a compact cache hit summary shared by reports, terminal
// output, and CI check/comment surfaces.
func CacheText(t Totals) string {
	return fmt.Sprintf("Cache: %d/%d rollouts hit, saved $%.4f / %s",
		t.Cache.RolloutsHit, t.Cache.RolloutsTotal, t.Cache.SavedCostUSD, formatSavedLatency(t.Cache.SavedLatencyMS))
}
func formatSavedLatency(ms int64) string {
	if ms <= 0 {
		return "~0s"
	}
	if ms < 1000 {
		return fmt.Sprintf("~%dms", ms)
	}
	seconds := ms / 1000
	if seconds < 60 {
		return fmt.Sprintf("~%ds", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("~%dm", minutes)
	}
	return fmt.Sprintf("~%dh%dm", minutes/60, minutes%60)
}
func durationText(r core.Run) string {
	if r.FinishedAt == nil {
		return "running"
	}
	d := r.FinishedAt.Sub(r.StartedAt)
	if d < 0 {
		return "unknown"
	}
	return d.Round(time.Millisecond).String()
}
func writeCodeBlock(b *strings.Builder, label, text string) {
	if text == "" {
		fmt.Fprintf(b, "- **%s:** _(empty)_\n\n", label)
		return
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	fmt.Fprintf(b, "**%s**\n\n%stext\n%s\n%s\n\n", label, fence, text, fence)
}
func mdEscape(v string) string {
	v = strings.ReplaceAll(v, "&", "&amp;")
	v = strings.ReplaceAll(v, "<", "&lt;")
	v = strings.ReplaceAll(v, ">", "&gt;")
	v = strings.ReplaceAll(v, "[", "\\[")
	v = strings.ReplaceAll(v, "]", "\\]")
	v = strings.ReplaceAll(v, "(", "\\(")
	v = strings.ReplaceAll(v, ")", "\\)")
	v = strings.ReplaceAll(v, "@", "@\u200b")
	return v
}
func mdCell(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	v = mdEscape(v)
	return strings.ReplaceAll(v, "|", "\\|")
}
func hasScorers(s *Summary) bool {
	for _, c := range s.Cells {
		if len(c.Scorers) > 0 {
			return true
		}
	}
	return false
}
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Errors   int          `xml:"errors,attr"`
	Skipped  int          `xml:"skipped,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}
type junitSuite struct {
	Name      string          `xml:"name,attr"`
	Tests     int             `xml:"tests,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	Skipped   int             `xml:"skipped,attr"`
	TestCases []junitTestCase `xml:"testcase"`
}
type junitTestCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	Error     *junitFailure `xml:"error,omitempty"`
	Skipped   *struct{}     `xml:"skipped,omitempty"`
}
type junitFailure struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func JUnit(run *core.Run, results []core.Result) []byte {
	root := junitSuites{Name: run.Evaluation}
	byCell := map[string][]core.Result{}
	var order []string
	for _, r := range results {
		l := r.Cell.Label()
		if _, ok := byCell[l]; !ok {
			order = append(order, l)
		}
		byCell[l] = append(byCell[l], r)
	}
	sort.Strings(order)
	for _, l := range order {
		suite := junitSuite{Name: l}
		for _, r := range byCell[l] {
			tc := junitTestCase{Name: fmt.Sprintf("%s[trial %d]", r.CaseID, r.Trial), Classname: "agore-eval", Time: fmt.Sprintf("%.3f", float64(r.Usage.LatencyMS)/1000)}
			switch r.Status {
			case core.StatusFailed:
				suite.Failures++
				tc.Failure = &junitFailure{Message: firstLine(r.Error), Body: scoreDetails(r)}
			case core.StatusError:
				suite.Errors++
				tc.Error = &junitFailure{Message: firstLine(r.Error), Body: scoreDetails(r)}
			case core.StatusSkipped:
				suite.Skipped++
				tc.Skipped = &struct{}{}
			}
			suite.Tests++
			suite.TestCases = append(suite.TestCases, tc)
		}
		root.Tests += suite.Tests
		root.Failures += suite.Failures
		root.Errors += suite.Errors
		root.Skipped += suite.Skipped
		root.Suites = append(root.Suites, suite)
	}
	b, err := xml.MarshalIndent(root, "", "  ")
	if err != nil {
		return []byte(`<testsuites/>`)
	}
	return append([]byte(xml.Header), b...)
}
func scoreDetails(r core.Result) string {
	var p []string
	for _, s := range r.Scores {
		p = append(p, fmt.Sprintf("%s=%s (%.1f) %s", s.GraderID, s.Label, s.Value*100, s.Rationale))
	}
	if r.Error != "" {
		p = append([]string{r.Error}, p...)
	}
	return strings.Join(p, "\n")
}
func JSON(s *Summary) ([]byte, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
func compactArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	b, err := json.Marshal(args)
	if err != nil {
		return fmt.Sprint(args)
	}
	t := string(b)
	if len(t) > 180 {
		t = t[:180] + "…"
	}
	return t
}
