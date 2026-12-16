package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

func sample() (*core.Run, []core.Result) {
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_1", Evaluation: "sample", StartedAt: now, FinishedAt: &now, Trials: 1,
		Cells:   []core.Cell{{Agent: "a", Benchmark: "b"}},
		Metrics: []string{"pass_rate", "mean_score", "cost_usd", "latency_ms", "error_rate"},
	}
	results := []core.Result{
		{ID: "1", RunID: run.ID, CaseID: "c1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed,
			Usage: core.Usage{CostUSD: 0.1, LatencyMS: 100}, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored", Rationale: "matched"}}},
		{ID: "2", RunID: run.ID, CaseID: "c2", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed,
			Usage: core.Usage{CostUSD: 0.2, LatencyMS: 300}, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored"}}},
		{ID: "3", RunID: run.ID, CaseID: "c3", Cell: run.Cells[0], Trial: 1, Status: core.StatusError,
			Error: "boom", Usage: core.Usage{LatencyMS: 200}},
		{ID: "4", RunID: run.ID, CaseID: "c4", Cell: run.Cells[0], Trial: 1, Status: core.StatusSkipped,
			Usage: core.Usage{LatencyMS: 100}},
	}
	return run, results
}

func TestBuild(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	if s.Total.Results != 4 || s.Total.Passed != 1 || s.Total.Failed != 1 || s.Total.Errors != 1 || s.Total.Skipped != 1 {
		t.Fatalf("totals = %+v", s.Total)
	}
	if s.Total.PassRate != 1.0/3.0 || s.Total.PassAtK != 1.0/3.0 || s.Total.PassHatK != 1.0/3.0 || s.Total.MeanScore != 0.5 {
		t.Fatalf("totals = %+v", s.Total)
	}
	if s.Total.LatencyMS != 175 || len(s.Cells) != 1 || s.Cells[0].Scorers["exact"].Count != 2 {
		t.Fatalf("cells = %+v", s.Cells)
	}
}

// B6: pass@k and pass^k group by (Cell, Case) and use the combinatorial estimator.
func TestB6PassAtKPassHatKMultiCell(t *testing.T) {
	cellA := core.Cell{Agent: "a", Benchmark: "b"}
	cellB := core.Cell{Agent: "b", Benchmark: "b"}
	run := &core.Run{ID: "run_k", Evaluation: "k", Trials: 2, Cells: []core.Cell{cellA, cellB}}
	var results []core.Result
	add := func(cell core.Cell, caseID string, trial int, status core.Status) {
		results = append(results, core.Result{ID: caseID + cell.Agent, CaseID: caseID, Cell: cell, Trial: trial, Status: status})
	}
	add(cellA, "c1", 1, core.StatusPassed)
	add(cellA, "c1", 2, core.StatusPassed)
	add(cellB, "c1", 1, core.StatusFailed)
	add(cellB, "c1", 2, core.StatusFailed)
	s := Build(run, results)
	if diff(s.Total.PassRate, 0.5) > 1e-9 {
		t.Fatalf("pass_rate = %v", s.Total.PassRate)
	}
	if diff(s.Total.PassAtK, 0.5) > 1e-9 || diff(s.Total.PassHatK, 0.5) > 1e-9 {
		t.Fatalf("pass@k=%v pass^k=%v, want 0.5/0.5", s.Total.PassAtK, s.Total.PassHatK)
	}
	if s.Cells[0].Totals.PassAtK != 1 || s.Cells[0].Totals.PassHatK != 1 || s.Cells[1].Totals.PassAtK != 0 || s.Cells[1].Totals.PassHatK != 0 {
		t.Fatalf("cells = %+v/%+v", s.Cells[0].Totals, s.Cells[1].Totals)
	}
}

func TestPassAtKCombinatorialPartial(t *testing.T) {
	cell := core.Cell{Agent: "a", Benchmark: "b"}
	run := &core.Run{ID: "run_partial", Evaluation: "k", Trials: 3, Cells: []core.Cell{cell}}
	results := []core.Result{
		{CaseID: "c1", Cell: cell, Trial: 1, Status: core.StatusPassed},
		{CaseID: "c1", Cell: cell, Trial: 2, Status: core.StatusPassed},
		{CaseID: "c1", Cell: cell, Trial: 3, Status: core.StatusFailed},
		{CaseID: "c2", Cell: cell, Trial: 1, Status: core.StatusFailed},
		{CaseID: "c2", Cell: cell, Trial: 2, Status: core.StatusFailed},
		{CaseID: "c2", Cell: cell, Trial: 3, Status: core.StatusFailed},
	}
	s := Build(run, results)
	// pass@3: c1 -> 1, c2 -> 0; pass^3: c1 -> 0, c2 -> 0.
	if diff(s.Total.PassAtK, 0.5) > 1e-9 || diff(s.Total.PassHatK, 0) > 1e-9 {
		t.Fatalf("pass@k=%v pass^k=%v", s.Total.PassAtK, s.Total.PassHatK)
	}
}

func TestPassAtKSingleTrialMatchesPassRate(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	if diff(s.Total.PassAtK, s.Total.PassRate) > 1e-9 || diff(s.Total.PassHatK, s.Total.PassRate) > 1e-9 {
		t.Fatalf("pass@1=%v pass^1=%v rate=%v", s.Total.PassAtK, s.Total.PassHatK, s.Total.PassRate)
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestRenderers(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	md := string(Markdown(s))
	for _, want := range []string{"# sample", "## Overview", "## Summary", "## Case Matrix", "## Failures", "## Details", "| Metric |", "| Case |", "agent=a", "boom", "## Scorers", "**Rationales**"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	summary := string(MarkdownSummary(s))
	for _, unwanted := range []string{"## Details", "**Input**", "**Final**"} {
		if strings.Contains(summary, unwanted) {
			t.Fatalf("summary unexpectedly contains %q", unwanted)
		}
	}
	junit := string(JUnit(run, results))
	for _, want := range []string{"<testsuites", "<testsuite", "<failure", "<error", "<skipped"} {
		if !strings.Contains(junit, want) {
			t.Fatalf("junit missing %q", want)
		}
	}
	b, err := JSON(s)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(b, &back); err != nil || back["total"] == nil {
		t.Fatalf("json = %s err=%v", b, err)
	}
}

func TestMetricValuesAndScorerWeightedTotal(t *testing.T) {
	cases := map[string]string{"pass_rate": "65.6%", "pass@k": "75.0%", "pass^k": "25.0%", "error_rate": "10.0%", "mean_score": "65.6"}
	totals := Totals{PassRate: 0.656, PassAtK: 0.75, PassHatK: 0.25, ErrorRate: 0.1, MeanScore: 0.656}
	for metric, want := range cases {
		if got := MetricValue(metric, totals); got != want {
			t.Fatalf("MetricValue(%q) = %q want %q", metric, got, want)
		}
	}
	cellA := core.Cell{Agent: "a", Benchmark: "b"}
	cellB := core.Cell{Agent: "b", Benchmark: "b"}
	run := &core.Run{ID: "r", Cells: []core.Cell{cellA, cellB}, Trials: 1, Metrics: []string{"scorer.quality"}}
	results := []core.Result{
		{ID: "a1", CaseID: "a1", Cell: cellA, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 0.5, Status: "scored"}}},
		{ID: "a2", CaseID: "a2", Cell: cellA, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
		{ID: "b1", CaseID: "b1", Cell: cellB, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
	}
	s := Build(run, results)
	if got := MetricValue("scorer.quality", s); got != "83.3" {
		t.Fatalf("total scorer = %q", got)
	}
	if got := CellMetricValue("scorer.quality", s.Cells[0]); got != "75.0" {
		t.Fatalf("cell scorer = %q", got)
	}
}

func TestHTMLInteractiveOfflineWithDiff(t *testing.T) {
	run, results := sample()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "out.txt"), []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := session.Create(filepath.Join(t.TempDir(), "sess"), session.Manifest{SessionID: "ses1"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := sess.Workspace.Snapshot(ws)
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte("do it"))
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "assistant"}}, []byte("done"))
	_, _ = sess.Append(session.Record{Type: session.TypeToolCall, Turn: 1, Attrs: map[string]any{"gen_ai.tool.name": "write_file", "gen_ai.tool.call.arguments": map[string]any{"path": "out.txt"}}})
	_, _ = sess.Append(session.Record{Type: session.TypeToolResult, Turn: 1, Attrs: map[string]any{"gen_ai.tool.name": "write_file", "gen_ai.tool.call.result": map[string]any{"path": "out.txt"}}})
	_ = os.WriteFile(filepath.Join(ws, "out.txt"), []byte("after"), 0o644)
	after, _ := sess.Workspace.Snapshot(ws)
	_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{session.AttrWorkspaceTree: before}})
	_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 1, Attrs: map[string]any{session.AttrWorkspaceTree: after}})
	_ = sess.Close()

	results[0].SessionID = "ses1"
	results[1].Tags = []string{"smoke"}
	s := Build(run, results)
	s.Sessions = map[string]*session.Session{"ses1": sess}
	html := string(HTML(s))
	for _, want := range []string{"Matrix", "filter-status", "filter-cell", "filter-tag", "filter-keyword", "Case Detail", "Workspace Diff", "out.txt", "before", "after", "boom", "agent=a", "<!--"} {
		if want == "<!--" {
			continue
		}
		if !strings.Contains(html, want) {
			t.Fatalf("html missing %q", want)
		}
	}
	for _, unwanted := range []string{"__AGORE_REPORT_DATA__", "<script src=", "fonts.googleapis.com", "cdn."} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("html unexpectedly contains %q", unwanted)
		}
	}
	// Embedded JSON payload must be valid and carry results with tags/tools/diff.
	start := strings.Index(html, `<script id="report-data" type="application/json">`)
	end := strings.Index(html, "</script>")
	if start < 0 || end <= start {
		t.Fatalf("html missing embedded data script")
	}
	raw := html[start+strings.Index(html[start:], ">")+1 : end]
	raw = strings.ReplaceAll(raw, `<\\/`, `</`)
	var payload struct {
		Total struct {
			Scorers map[string]ScorerSummary `json:"scorers"`
		} `json:"total"`
		Results []struct {
			CaseID string   `json:"case_id"`
			Tags   []string `json:"tags"`
			Turns  []Turn   `json:"turns"`
			Tools  []any    `json:"tools"`
			Diff   []struct {
				Path   string `json:"path"`
				Op     string `json:"op"`
				Before string `json:"before"`
				After  string `json:"after"`
			} `json:"diff"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("embedded payload: %v", err)
	}
	if payload.Total.Scorers["exact"].Count != 2 {
		t.Fatalf("total scorers = %+v", payload.Total.Scorers)
	}
	found := false
	for _, r := range payload.Results {
		if r.CaseID != "c1" {
			continue
		}
		if len(r.Tools) != 1 || len(r.Diff) != 1 || len(r.Turns) != 1 {
			t.Fatalf("payload detail: %+v", r)
		}
		if r.Turns[0].Index != 1 || r.Turns[0].Input != "do it" || r.Turns[0].Final != "done" {
			t.Fatalf("turns = %+v", r.Turns)
		}
		d := r.Diff[0]
		if d.Path != "out.txt" || d.Before != "before" || d.After != "after" {
			t.Fatalf("diff = %+v", d)
		}
		found = true
	}
	if !found {
		t.Fatalf("payload missing tool/diff detail: %s", raw[:min(len(raw), 500)])
	}
}

func TestHTMLSingleSnapshotDiffsEmptyTree(t *testing.T) {
	run, results := sample()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "created.txt"), []byte("hello after"), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := session.Create(filepath.Join(t.TempDir(), "sess"), session.Manifest{SessionID: "ses_single"})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := sess.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 1, Attrs: map[string]any{session.AttrWorkspaceTree: tree}})
	_ = sess.Close()
	results[0].SessionID = "ses_single"
	s := Build(run, results)
	s.Sessions = map[string]*session.Session{"ses_single": sess}
	html := string(HTML(s))
	start := strings.Index(html, `<script id="report-data" type="application/json">`)
	end := strings.Index(html, "</script>")
	if start < 0 || end <= start {
		t.Fatal("html missing embedded data script")
	}
	raw := strings.ReplaceAll(html[start+strings.Index(html[start:], ">")+1:end], `<\\/`, `</`)
	var payload struct {
		Results []struct {
			CaseID string `json:"case_id"`
			Diff   []struct {
				Path   string `json:"path"`
				Before string `json:"before"`
				After  string `json:"after"`
			} `json:"diff"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	for _, r := range payload.Results {
		if r.CaseID != "c1" {
			continue
		}
		if len(r.Diff) != 1 || r.Diff[0].Path != "created.txt" || r.Diff[0].Before != "" || r.Diff[0].After != "hello after" {
			t.Fatalf("single snapshot diff = %+v", r.Diff)
		}
		return
	}
	t.Fatal("missing c1 result")
}
