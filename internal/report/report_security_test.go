package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

func newTestSession(t testing.TB, dir, id string) *session.Session {
	t.Helper()
	sess, err := session.Create(dir, session.Manifest{SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func TestLoadSessionsRejectsTraversalAbsoluteAndSymlinks(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, "run")
	outsideDir := filepath.Join(root, "outside")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	valid := newTestSession(t, filepath.Join(runDir, "sessValid"), "valid")
	_ = valid.Close()
	outside := newTestSession(t, filepath.Join(outsideDir, "sessOutside"), "outside")
	_ = outside.Close()
	if err := os.Symlink(filepath.Join(outsideDir, "sessOutside"), filepath.Join(runDir, "sessLink")); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(runDir, "fakeSess")
	if err := os.MkdirAll(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outsideDir, "sessOutside", "manifest.json"), filepath.Join(fake, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	results := []core.Result{
		{SessionID: "valid", SessionPath: "sessValid"},
		{SessionID: "abs", SessionPath: filepath.Join(outsideDir, "sessOutside")},
		{SessionID: "trav", SessionPath: "../outside/sessOutside"},
		{SessionID: "deep", SessionPath: "sessValid/../../outside/sessOutside"},
		{SessionID: "symlink", SessionPath: "sessLink"},
		{SessionID: "symlinkManifest", SessionPath: "fakeSess"},
	}
	got := LoadSessions(runDir, results)
	if len(got) != 1 || got["valid"] == nil {
		t.Fatalf("LoadSessions loaded %d sessions (%v), want only valid", len(got), got)
	}
	for _, bad := range []string{"abs", "trav", "deep", "symlink", "symlinkManifest"} {
		if got[bad] != nil {
			t.Fatalf("LoadSessions accepted escaped/symlinked session %q", bad)
		}
	}
}

func TestSummaryCachesParsedSessionRecords(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, "run")
	sessDir := filepath.Join(runDir, "sessions", "ses1")
	sess := newTestSession(t, sessDir, "ses1")
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte("do it"))
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "assistant"}}, []byte("done"))
	_, _ = sess.Append(session.Record{Type: session.TypeToolCall, Turn: 1, Attrs: map[string]any{"gen_ai.tool.name": "read_file", "gen_ai.tool.call.arguments": map[string]any{"path": "a.txt"}}})
	_ = sess.Close()

	run, results := sample()
	results[0].SessionID = "ses1"
	results[0].SessionPath = "sessions/ses1"
	s := Build(run, results)
	s.Sessions = LoadSessions(runDir, results)
	if s.Sessions["ses1"] == nil {
		t.Fatal("valid session not loaded")
	}
	// First render populates the per-Summary record cache.
	if md := string(Markdown(s)); !strings.Contains(md, "read_file") {
		t.Fatalf("markdown missing session detail:\n%s", md)
	}
	if err := os.Remove(filepath.Join(sessDir, "session.jsonl")); err != nil {
		t.Fatal(err)
	}
	// Later renders must use the cached records rather than re-reading session.jsonl.
	html := string(HTML(s))
	start := strings.Index(html, `<script id="report-data" type="application/json">`)
	if start < 0 {
		t.Fatal("html missing report-data")
	}
	start += len(`<script id="report-data" type="application/json">`)
	end := strings.Index(html[start:], "</script>")
	raw := strings.ReplaceAll(html[start:start+end], `<\/`, `</`)
	var payload struct {
		Results []struct {
			Turns []Turn          `json:"turns"`
			Tools []core.ToolCall `json:"tools"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Results) == 0 || len(payload.Results[0].Turns) != 1 || len(payload.Results[0].Tools) != 1 {
		t.Fatalf("cached records not reused in HTML payload: %+v", payload.Results)
	}
	if !strings.Contains(string(Markdown(s)), "read_file") {
		t.Fatal("cached records not reused in second markdown render")
	}
	s.RefreshComparisons()
}

func TestMarkdownEscapesHTMLMarkdownLinksAndMentions(t *testing.T) {
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_inj", Evaluation: "<script>alert(1)</script> @octocat",
		Description: "Read ![phish](https://evil.example/x.png) and [click](https://evil.example) <img src=x onerror=alert(1)> @victim",
		StartedAt:   now, FinishedAt: &now, Trials: 1,
		Cells: []core.Cell{{Agent: "a", Benchmark: "b", Skill: "<b>[skill](https://evil.example)"}},
	}
	cell := core.Cell{Agent: "a", Benchmark: "b", Skill: "<b>[skill](https://evil.example)"}
	results := []core.Result{{
		ID: "1", CaseID: "case-[x](https://evil.example) @team", Cell: cell, Trial: 1, Status: core.StatusError,
		Error:  "Error: [link](https://evil.example) ![img](https://evil.example/i.png) <a href=\"x\">click</a> @maintainer",
		Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored", Rationale: "See [bad](https://evil.example) <b>bold</b> @reviewer"}},
	}}
	s := Build(run, results)
	summary := string(MarkdownSummary(s))
	for _, forbidden := range []string{
		"<script", "<img", "<a href", "<b>", "](https://evil", "@octocat", "@victim", "@team", "@maintainer", "@reviewer",
	} {
		if strings.Contains(summary, forbidden) {
			t.Fatalf("summary markdown contains forbidden %q:\n%s", forbidden, summary)
		}
	}
	for _, want := range []string{"&lt;script&gt;", "&lt;img", "&lt;a href", "@\u200bmaintainer", "&lt;a href=\"x\"&gt;click&lt;/a&gt;"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary markdown missing sanitized %q:\n%s", want, summary)
		}
	}
	full := string(Markdown(s))
	for _, want := range []string{"\\[link\\]\\(https://evil.example\\)", "&lt;b&gt;bold&lt;/b&gt;", "@\u200breviewer"} {
		if !strings.Contains(full, want) {
			t.Fatalf("full markdown missing sanitized detail %q:\n%s", want, full)
		}
	}
}

func TestHTMLLargeResultSetTruncation(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	const files = 25
	for i := 0; i < files; i++ {
		f := filepath.Join(ws, fmt.Sprintf("f%02d.txt", i))
		if err := os.WriteFile(f, []byte("old-"+strings.Repeat("a", 30000)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sess := newTestSession(t, filepath.Join(root, "run", "sessions", "big"), "big")
	before, err := sess.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < files; i++ {
		f := filepath.Join(ws, fmt.Sprintf("f%02d.txt", i))
		if err := os.WriteFile(f, []byte("new-"+strings.Repeat("b", 30000)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	after, err := sess.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte(strings.Repeat("u", 50000)))
	_, _ = sess.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "assistant"}}, []byte(strings.Repeat("f", 50000)))
	for i := 0; i < 100; i++ {
		id := fmt.Sprintf("call-%d", i)
		_, _ = sess.Append(session.Record{Type: session.TypeToolCall, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "big_tool", "gen_ai.tool.call.id": id,
			"gen_ai.tool.call.arguments": map[string]any{"payload": strings.Repeat("a", 30000)},
		}})
		_, _ = sess.Append(session.Record{Type: session.TypeToolResult, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "big_tool", "gen_ai.tool.call.id": id,
			"gen_ai.tool.call.result": map[string]any{"output": strings.Repeat("r", 60000)},
		}})
	}
	_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{session.AttrWorkspaceTree: before}})
	_, _ = sess.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 1, Attrs: map[string]any{session.AttrWorkspaceTree: after}})
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	run := &core.Run{ID: "run_big", Evaluation: "big", StartedAt: now, FinishedAt: &now, Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}}}
	results := []core.Result{{
		ID: "1", CaseID: "c1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed,
		SessionID: "big", SessionPath: "sessions/big",
		Input:  strings.Repeat("i", 200000),
		Final:  strings.Repeat("o", 200000),
		Answer: strings.Repeat("a", 200000),
		Error:  strings.Repeat("e", 200000),
		Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored", Rationale: strings.Repeat("q", 100000)}},
	}}
	s := Build(run, results)
	s.Sessions = LoadSessions(filepath.Join(root, "run"), results)
	html := string(HTML(s))
	if len(html) > 5<<20 {
		t.Fatalf("HTML size = %d bytes, want <= 5 MiB", len(html))
	}
	start := strings.Index(html, `<script id="report-data" type="application/json">`)
	if start < 0 {
		t.Fatal("html missing report-data")
	}
	start += len(`<script id="report-data" type="application/json">`)
	end := strings.Index(html[start:], "</script>")
	raw := strings.ReplaceAll(html[start:start+end], `<\/`, `</`)
	var payload struct {
		Results []htmlResult `json:"results"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Results) != 1 {
		t.Fatalf("results = %d", len(payload.Results))
	}
	r := payload.Results[0]
	for name, field := range map[string]string{"input": r.Input, "final": r.Final, "answer": r.Answer, "error": r.Error} {
		if len(field) > htmlFieldLimit || !strings.Contains(field, "truncated") {
			t.Fatalf("%s len=%d not truncated with notice", name, len(field))
		}
	}
	if len(r.Turns) == 0 {
		t.Fatal("missing turns")
	}
	for _, turn := range r.Turns {
		if len(turn.Input) > htmlTurnFieldLimit || len(turn.Final) > htmlTurnFieldLimit {
			t.Fatalf("turn not truncated: input=%d final=%d", len(turn.Input), len(turn.Final))
		}
		if !strings.Contains(turn.Input, "truncated") || !strings.Contains(turn.Final, "truncated") {
			t.Fatal("turn truncation notice missing")
		}
	}
	if len(r.Tools) > htmlMaxToolCalls {
		t.Fatalf("tools = %d, want <= %d", len(r.Tools), htmlMaxToolCalls)
	}
	if last := r.Tools[len(r.Tools)-1]; last.Status != "truncated" {
		t.Fatalf("missing tool truncation marker: %+v", last)
	}
	for _, call := range r.Tools {
		args, _ := json.Marshal(call.Args)
		result, _ := json.Marshal(call.Result)
		if len(args) > htmlToolArgsLimit {
			t.Fatalf("tool args size = %d, want <= %d", len(args), htmlToolArgsLimit)
		}
		if len(result) > htmlToolResultLimit {
			t.Fatalf("tool result size = %d, want <= %d", len(result), htmlToolResultLimit)
		}
	}
	if len(r.Diff) > htmlMaxDiffFiles {
		t.Fatalf("diff files = %d, want <= %d", len(r.Diff), htmlMaxDiffFiles)
	}
	if last := r.Diff[len(r.Diff)-1]; last.Op != "truncated" || !strings.Contains(last.Path, "omitted") {
		t.Fatalf("missing diff truncation marker: %+v", last)
	}
	for _, d := range r.Diff {
		if len(d.Before) > htmlDiffFileLimit || len(d.After) > htmlDiffFileLimit {
			t.Fatalf("diff file %s not capped: before=%d after=%d", d.Path, len(d.Before), len(d.After))
		}
	}
	if len(r.Scores) != 1 || len(r.Scores[0].Rationale) > htmlScoreTextLimit || !strings.Contains(r.Scores[0].Rationale, "truncated") {
		t.Fatalf("score rationale not truncated: %d", len(r.Scores[0].Rationale))
	}
}

func buildLargeToolSummary(b *testing.B, toolCalls int, resultBytes int) *Summary {
	b.Helper()
	root := b.TempDir()
	sess := newTestSession(b, filepath.Join(root, "sessions", "big"), "big")
	payload := strings.Repeat("r", resultBytes)
	for i := 0; i < toolCalls; i++ {
		id := fmt.Sprintf("call-%d", i)
		_, _ = sess.Append(session.Record{Type: session.TypeToolCall, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "big_tool", "gen_ai.tool.call.id": id,
			"gen_ai.tool.call.arguments": map[string]any{"path": "a.txt"},
		}})
		_, _ = sess.Append(session.Record{Type: session.TypeToolResult, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "big_tool", "gen_ai.tool.call.id": id,
			"gen_ai.tool.call.result": map[string]any{"output": payload},
		}})
	}
	_ = sess.Close()
	now := time.Now().UTC()
	run := &core.Run{ID: "run_bench", Evaluation: "bench", StartedAt: now, FinishedAt: &now, Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}}}
	results := []core.Result{{ID: "1", CaseID: "c1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed, SessionID: "big", SessionPath: "sessions/big"}}
	s := Build(run, results)
	s.Sessions = LoadSessions(root, results)
	if len(s.Sessions) != 1 {
		b.Fatal("failed to load benchmark session")
	}
	return s
}

func BenchmarkHTMLWithManyLargeToolCalls(b *testing.B) {
	s := buildLargeToolSummary(b, 1000, 16<<10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := HTML(s)
		if len(out) > 4<<20 {
			b.Fatalf("HTML size = %d, want <= 4 MiB", len(out))
		}
	}
}
