package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed template.html
var htmlTemplate string

const (
	htmlFieldLimit      = 32 << 10
	htmlToolArgsLimit   = 4 << 10
	htmlToolResultLimit = 8 << 10
	htmlMaxToolCalls    = 64
	htmlTurnFieldLimit  = 16 << 10
	htmlMaxDiffFiles    = 20
	htmlDiffFileLimit   = 20000
	htmlScoreTextLimit  = 8 << 10
)

type htmlPayload struct {
	Run         core.Run      `json:"run"`
	Schema      string        `json:"schema,omitempty"`
	Metrics     []string      `json:"metrics"`
	Total       Totals        `json:"total"`
	Cells       []CellSummary `json:"cells"`
	Comparisons []Comparison  `json:"comparisons,omitempty"`
	Results     []htmlResult  `json:"results"`
}
type htmlResult struct {
	ID          string          `json:"id"`
	CaseID      string          `json:"case_id"`
	Trial       int             `json:"trial"`
	Status      string          `json:"status"`
	Cell        core.Cell       `json:"cell"`
	CellLabel   string          `json:"cell_label"`
	Tags        []string        `json:"tags,omitempty"`
	Input       string          `json:"input,omitempty"`
	Final       string          `json:"final,omitempty"`
	Answer      string          `json:"answer,omitempty"`
	Error       string          `json:"error,omitempty"`
	Usage       core.Usage      `json:"usage"`
	Scores      []core.Score    `json:"scores,omitempty"`
	Turns       []Turn          `json:"turns,omitempty"`
	Tools       []core.ToolCall `json:"tools,omitempty"`
	Diff        []htmlDiff      `json:"diff,omitempty"`
	SessionPath string          `json:"session_path,omitempty"`
}
type htmlDiff struct {
	Path   string `json:"path"`
	Op     string `json:"op"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func HTML(s *Summary) []byte {
	return HTMLWithTemplate(s, htmlTemplate)
}

var reportDataScriptRE = regexp.MustCompile(`(?i)(<script[^>]*\bid=["']report-data["'][^>]*>)[\s\S]*?(</script>)`)

// HTMLWithTemplate renders s into a self-contained single-file HTML template.
// The template may contain __AGORE_REPORT_DATA__ or an existing <script id="report-data"> element.
func HTMLWithTemplate(s *Summary, templateHTML string) []byte {
	payload := htmlPayload{Run: s.Run, Schema: s.Schema, Metrics: s.Metrics, Total: s.Total, Cells: s.Cells, Comparisons: s.Comparisons}
	for _, r := range s.Results {
		hr := htmlResult{
			ID: r.ID, CaseID: r.CaseID, Trial: r.Trial, Status: string(r.Status), Cell: r.Cell,
			CellLabel: r.Cell.Label(), Tags: r.Tags,
			Input: truncateText(r.Input, htmlFieldLimit), Final: truncateText(r.Final, htmlFieldLimit),
			Answer: truncateText(r.Answer, htmlFieldLimit), Error: truncateText(r.Error, htmlFieldLimit),
			Usage: r.Usage, Scores: sanitizeHTMLScores(r.Scores), SessionPath: r.SessionPath,
		}
		if sess := s.Sessions[r.SessionID]; sess != nil {
			records := s.recordsFor(sess)
			hr.Turns = truncateTurns(TurnsFromRecords(records, sess))
			calls := trajectory.ToolCalls(trajectory.Build(records))
			hr.Tools = truncateHTMLTools(calls)
			hr.Diff = truncateHTMLDiffs(workspaceDiff(sess, records))
		}
		payload.Results = append(payload.Results, hr)
	}
	if payload.Results == nil {
		payload.Results = []htmlResult{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return []byte("<!doctype html><p>report error</p>")
	}
	safe := strings.ReplaceAll(string(raw), "</", "<\\/")
	// Prefer the dedicated <script id="report-data"> element first: bundled SPA
	// JavaScript may itself reference the "__AGORE_REPORT_DATA__" literal.
	if loc := reportDataScriptRE.FindStringSubmatchIndex(templateHTML); loc != nil {
		// Splice by byte offsets so '$' sequences inside JSON are never expanded.
		var b strings.Builder
		b.Grow(len(templateHTML) + len(safe))
		b.WriteString(templateHTML[:loc[0]])
		b.WriteString(templateHTML[loc[2]:loc[3]])
		b.WriteString(safe)
		b.WriteString(templateHTML[loc[4]:loc[5]])
		b.WriteString(templateHTML[loc[1]:])
		return []byte(b.String())
	}
	if strings.Contains(templateHTML, "__AGORE_REPORT_DATA__") {
		return []byte(strings.Replace(templateHTML, "__AGORE_REPORT_DATA__", safe, 1))
	}
	return []byte(templateHTML)
}

func truncateText(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	cut := limit - 64
	if cut < 0 {
		cut = 0
	}
	for {
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		suffix := fmt.Sprintf("\n...[truncated: %d bytes omitted]", len(s)-cut)
		if cut+len(suffix) <= limit {
			return s[:cut] + suffix
		}
		if cut == 0 {
			if len(suffix) > limit {
				return suffix[:limit]
			}
			return suffix
		}
		cut -= len(suffix)
		if cut < 0 {
			cut = 0
		}
	}
}

func truncateJSONField(v map[string]any, limit int) map[string]any {
	if len(v) == 0 {
		return v
	}
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"_truncated": "...[truncated: unserializable field]"}
	}
	if len(b) <= limit {
		return v
	}
	total := len(b)
	cut := limit - 192
	if cut < 0 {
		cut = 0
	}
	for {
		if cut > len(b) {
			cut = len(b)
		}
		preview := string(b[:cut])
		for len(preview) > 0 && !utf8.ValidString(preview) {
			preview = preview[:len(preview)-1]
		}
		wrapper := map[string]any{
			"_truncated":      true,
			"_omitted_bytes":  total - len(preview),
			"_truncated_note": "...[truncated]",
			"preview":         preview + "...[truncated]",
		}
		out, merr := json.Marshal(wrapper)
		if merr == nil && len(out) <= limit {
			return wrapper
		}
		if cut == 0 {
			return map[string]any{"_truncated": fmt.Sprintf("...[truncated: %d bytes omitted]", total)}
		}
		cut -= 64
		if cut < 0 {
			cut = 0
		}
	}
}

func truncateHTMLTool(c core.ToolCall) core.ToolCall {
	c.Args = truncateJSONField(c.Args, htmlToolArgsLimit)
	c.Result = truncateJSONField(c.Result, htmlToolResultLimit)
	return c
}

func truncateHTMLTools(calls []core.ToolCall) []core.ToolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]core.ToolCall, 0, min(len(calls), htmlMaxToolCalls))
	if len(calls) <= htmlMaxToolCalls {
		for _, c := range calls {
			out = append(out, truncateHTMLTool(c))
		}
		return out
	}
	keep := htmlMaxToolCalls - 1
	for _, c := range calls[:keep] {
		out = append(out, truncateHTMLTool(c))
	}
	omitted := len(calls) - keep
	out = append(out, core.ToolCall{
		ID: "truncated", Name: "...", Status: "truncated",
		Args:   map[string]any{"omitted_tool_calls": omitted},
		Result: map[string]any{"_truncated": fmt.Sprintf("...[truncated: %d additional tool calls omitted]", omitted)},
	})
	return out
}

func truncateTurns(turns []Turn) []Turn {
	for i := range turns {
		turns[i].Input = truncateText(turns[i].Input, htmlTurnFieldLimit)
		turns[i].Final = truncateText(turns[i].Final, htmlTurnFieldLimit)
	}
	return turns
}

func truncateHTMLDiffs(diffs []htmlDiff) []htmlDiff {
	if len(diffs) == 0 {
		return nil
	}
	if len(diffs) <= htmlMaxDiffFiles {
		return diffs
	}
	keep := htmlMaxDiffFiles - 1
	out := make([]htmlDiff, 0, htmlMaxDiffFiles)
	out = append(out, diffs[:keep]...)
	omitted := len(diffs) - keep
	out = append(out, htmlDiff{
		Path: fmt.Sprintf("... (%d more changed files omitted)", omitted),
		Op:   "truncated",
	})
	return out
}

func sanitizeHTMLScores(scores []core.Score) []core.Score {
	if len(scores) == 0 {
		return scores
	}
	out := make([]core.Score, len(scores))
	copy(out, scores)
	for i := range out {
		out[i].Rationale = truncateText(out[i].Rationale, htmlScoreTextLimit)
		if len(out[i].Evidence) > 0 {
			evidence := make([]string, len(out[i].Evidence))
			for j, e := range out[i].Evidence {
				evidence[j] = truncateText(e, htmlScoreTextLimit)
			}
			out[i].Evidence = evidence
		}
	}
	return out
}

func workspaceDiff(sess *session.Session, records []session.Record) []htmlDiff {
	var first, last string
	snapshots := 0
	initialOnly := false
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceSnapshot {
			continue
		}
		tree, _ := rec.Attrs[session.AttrWorkspaceTree].(string)
		if tree == "" {
			continue
		}
		if snapshots == 0 {
			first = tree
			initialOnly = rec.Turn <= 0
		}
		last = tree
		snapshots++
	}
	// A lone Turn 0 snapshot is only the pre-run state (e.g. the agent errored before
	// completing a turn). Diffing it against an empty tree would falsely mark untouched
	// initial files as added, so fall back to explicit workspace.change records.
	if snapshots > 0 && !(snapshots == 1 && initialOnly) {
		parent := first
		if snapshots == 1 {
			parent = ""
		}
		beforeTree, _ := sess.Workspace.LoadTree(parent)
		afterTree, _ := sess.Workspace.LoadTree(last)
		changes, err := sess.Workspace.Diff(parent, last)
		if err == nil && len(changes) > 0 {
			out := make([]htmlDiff, 0, len(changes))
			for _, change := range changes {
				d := htmlDiff{Path: change.Path, Op: change.Op}
				if change.Entry.Type == "file" {
					d.After = blobText(sess, change.Entry.Blob)
				}
				if prev, ok := beforeTree.Entries[change.Path]; ok && prev.Type == "file" {
					d.Before = blobText(sess, prev.Blob)
				}
				if next, ok := afterTree.Entries[change.Path]; ok && next.Type == "file" && d.After == "" {
					d.After = blobText(sess, next.Blob)
				}
				out = append(out, d)
			}
			return out
		}
	}
	var out []htmlDiff
	var lastTree session.Tree
	if last != "" {
		lastTree, _ = sess.Workspace.LoadTree(last)
	}
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceChange {
			continue
		}
		path, _ := rec.Attrs[session.AttrWorkspacePath].(string)
		op, _ := rec.Attrs[session.AttrWorkspaceOp].(string)
		if path == "" {
			continue
		}
		d := htmlDiff{Path: path, Op: op}
		if blob, _ := rec.Attrs[session.AttrWorkspaceBlob].(string); blob != "" {
			d.After = blobText(sess, blob)
		} else if entry, ok := lastTree.Entries[path]; ok && entry.Type == "file" {
			d.After = blobText(sess, entry.Blob)
		}
		out = append(out, d)
	}
	return out
}
func blobText(sess *session.Session, ref string) string {
	if ref == "" {
		return ""
	}
	b, err := sess.Workspace.ReadBlob(ref)
	if err != nil {
		return ""
	}
	return truncateText(string(b), htmlDiffFileLimit)
}
