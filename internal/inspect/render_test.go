package inspect

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func sampleReport() *Report {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	r := NewReport("agore-eval", "v0.1.0", "abc123", []string{"inspect", "eval.yaml"}, "/repo", start)
	r.Environment.Runtime = RuntimeInfo{Version: "v0.1.0", Commit: "abc123", Go: "go1.26.10", OS: "darwin", Arch: "arm64"}
	r.Environment.Paths = Paths{Workspace: "/repo", Config: "/repo/eval.yaml", Benchmark: "/repo/benchmark.yaml", Lock: "/repo/benchmark.lock.json"}
	r.Environment.Config = &ConfigInfo{Path: "/repo/eval.yaml", Name: "demo", Trials: 1, Cells: 1, Models: []string{"mock"}, MCPs: []string{"echo"}}
	r.Environment.Benchmark = &BenchmarkInfo{Name: "demo", Path: "/repo/benchmark.yaml", Cases: 3, Lock: "clean"}
	r.Environment.CatalogStatus = "not required"
	r.Environment.APIKeys = []APIKeyStatus{{Model: "mini", Env: "OPENAI_API_KEY", Set: false}}
	r.AddCheck(Check{ID: "config.parse", Name: "Parse YAML", Status: StatusPassed, Severity: SeverityError, Message: "ok"})
	r.AddCheck(Check{ID: "benchmark.lock", Name: "Check benchmark lock", Status: StatusWarning, Severity: SeverityWarning, Message: "lock missing", Location: &Location{Path: "/repo/benchmark.yaml", StartLine: 1}})
	r.AddCheck(Check{ID: "model.resolve", Name: "Resolve model mock", Status: StatusFailed, Severity: SeverityError, Message: "api_key_env is not set", Location: &Location{Path: "/repo/model.yaml", StartLine: 4, StartColumn: 3}})
	r.AddCheck(Check{ID: "catalog.models", Name: "Load model catalog", Status: StatusSkipped, Severity: SeverityError, Message: "skipped after failure"})
	r.Finalize(false)
	return r
}

func TestRenderText(t *testing.T) {
	ui.Init(true)
	r := sampleReport()
	for _, width := range []int{120, 80, 60} {
		out := RenderText(r, TextOptions{Width: width})
		if strings.Contains(out, "\x1b[") {
			t.Fatalf("width %d emitted ANSI: %q", width, out)
		}
		for _, want := range []string{"✓ pass", "! warn", "✗ fail", "- skip", "4 checks", "mcp=echo", "models.dev", "lock", "OPENAI_API_KEY"} {
			if !strings.Contains(out, want) {
				t.Fatalf("width %d missing %q:\n%s", width, want, out)
			}
		}
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			if w := lipgloss.Width(line); w > width {
				t.Fatalf("width %d line overflows (%d): %q", width, w, line)
			}
		}
	}
}

func TestRenderJSONAndMarkdown(t *testing.T) {
	r := sampleReport()
	b, err := RenderJSON(r)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil || got["schemaVersion"] != SchemaVersion {
		t.Fatalf("json = %s err=%v", b, err)
	}
	md := RenderMarkdown(r)
	for _, want := range []string{"# Inspection", "Resolve model mock", "benchmark.yaml:1"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
}

// Contract B: SARIF 2.1.0 shape, sorted rules, valid ruleIndex, message field,
// relative POSIX URI, real startLine, and fingerprint.
func TestRenderSARIFContractB(t *testing.T) {
	r := sampleReport()
	b, err := RenderSARIF(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []struct {
			ColumnKind string `json:"columnKind"`
			Tool       struct {
				Driver struct {
					Name           string `json:"name"`
					InformationURI string `json:"informationUri"`
					Rules          []struct {
						ID                   string                 `json:"id"`
						Name                 string                 `json:"name"`
						ShortDescription     struct{ Text string }  `json:"shortDescription"`
						DefaultConfiguration struct{ Level string } `json:"defaultConfiguration"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				RuleIndex *int   `json:"ruleIndex"`
				Level     string `json:"level"`
				Message   *struct {
					Text string `json:"text"`
				} `json:"message"`
				Msg       json.RawMessage `json:"msg"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region *struct {
							StartLine   int `json:"startLine"`
							StartColumn int `json:"startColumn"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
				PartialFingerprints map[string]string `json:"partialFingerprints"`
			} `json:"results"`
			Invocations []struct {
				ExecutionSuccessful bool `json:"executionSuccessful"`
				ExitCode            int  `json:"exitCode"`
			} `json:"invocations"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != sarifSchema || got.Version != "2.1.0" || len(got.Runs) != 1 {
		t.Fatalf("sarif header = %+v", got)
	}
	run := got.Runs[0]
	if run.ColumnKind != "utf16CodeUnits" || run.Tool.Driver.Name != "agore-eval" || run.Tool.Driver.InformationURI != "https://eval.agore.dev" {
		t.Fatalf("run header = %+v", run.Tool.Driver)
	}
	if len(run.Results) != 2 {
		t.Fatalf("results = %d, want 2", len(run.Results))
	}
	rules := run.Tool.Driver.Rules
	for i := 1; i < len(rules); i++ {
		if rules[i-1].ID >= rules[i].ID {
			t.Fatalf("rules not sorted: %+v", rules)
		}
	}
	for _, res := range run.Results {
		if res.RuleIndex == nil || *res.RuleIndex < 0 || *res.RuleIndex >= len(rules) || rules[*res.RuleIndex].ID != res.RuleID {
			t.Fatalf("bad ruleIndex for %s: %v", res.RuleID, res.RuleIndex)
		}
		if res.Message == nil || res.Message.Text == "" || len(res.Msg) != 0 {
			t.Fatalf("result message = %+v msg=%s", res.Message, res.Msg)
		}
		if len(res.PartialFingerprints) == 0 || len(res.PartialFingerprints["primaryLocationLineHash"]) != 16 {
			t.Fatalf("fingerprint = %+v", res.PartialFingerprints)
		}
		if len(res.Locations) > 0 {
			loc := res.Locations[0].PhysicalLocation
			if strings.HasPrefix(loc.ArtifactLocation.URI, "/") || strings.HasPrefix(loc.ArtifactLocation.URI, "./") {
				t.Fatalf("uri not relative POSIX: %q", loc.ArtifactLocation.URI)
			}
			if loc.Region != nil && loc.Region.StartLine < 1 {
				t.Fatalf("startLine = %d", loc.Region.StartLine)
			}
		}
	}
	if run.Results[0].RuleID != "benchmark.lock" || run.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI != "benchmark.yaml" {
		t.Fatalf("first result = %+v", run.Results[0])
	}
	if run.Results[1].Locations[0].PhysicalLocation.Region.StartLine != 4 {
		t.Fatalf("second result = %+v", run.Results[1])
	}
	if run.Invocations[0].ExecutionSuccessful || run.Invocations[0].ExitCode != 1 {
		t.Fatalf("invocation = %+v", run.Invocations[0])
	}
}

func TestFinalizeStrictWarnings(t *testing.T) {
	r := NewReport("agore-eval", "v0.1.0", "abc123", nil, "/repo", time.Now().UTC())
	r.AddCheck(Check{ID: "benchmark.lock", Name: "Check benchmark lock", Status: StatusWarning, Severity: SeverityWarning, Message: "lock missing"})
	r.Finalize(false)
	if !r.Validation.Valid || r.Validation.ExitCode != 0 {
		t.Fatalf("non-strict result = %+v", r.Validation)
	}
	r.Finalize(true)
	if !r.Validation.Valid || r.Validation.ExitCode != 1 {
		t.Fatalf("strict result = %+v", r.Validation)
	}
}
