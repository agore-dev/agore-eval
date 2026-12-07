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
	r.Environment.Config = &ConfigInfo{Path: "/repo/eval.yaml", APIVersion: "agore-eval/v2", Kind: "Evaluation", Name: "demo", Trials: 1, Cells: 1, Models: []string{"mock"}, MCPs: []string{"echo"}}
	r.Environment.Benchmark = &BenchmarkInfo{Name: "demo", Path: "/repo/benchmark.yaml", Cases: 3, Lock: "clean"}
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
		for _, want := range []string{"✓ pass", "! warn", "✗ fail", "- skip", "4 checks", "mcp=echo"} {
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

func TestRenderJSON(t *testing.T) {
	r := sampleReport()
	b, err := RenderJSON(r)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["schemaVersion"] != SchemaVersion {
		t.Fatalf("schemaVersion = %v", got["schemaVersion"])
	}
}

func TestRenderSARIF(t *testing.T) {
	r := sampleReport()
	b, err := RenderSARIF(r)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI       string `json:"uri"`
							URIBaseID string `json:"uriBaseId"`
						} `json:"artifactLocation"`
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
	if got.Schema == "" || got.Version != "2.1.0" || len(got.Runs) != 1 {
		t.Fatalf("sarif header = %+v", got)
	}
	run := got.Runs[0]
	if len(run.Results) != 2 {
		t.Fatalf("results = %d, want 2", len(run.Results))
	}
	if run.Results[0].RuleID != "benchmark.lock" || run.Results[0].Level != "warning" {
		t.Fatalf("first result = %+v", run.Results[0])
	}
	if run.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI != "benchmark.yaml" {
		t.Fatalf("uri = %q", run.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
	}
	if run.Results[1].PartialFingerprints["agore/v1"] == "" {
		t.Fatal("missing fingerprint")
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
