package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/agore-dev/agore-eval/internal/inspect"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestInspectJSON(t *testing.T) {
	ui.Init(true)
	cmd := newInspectCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--format", "json", "--offline", filepath.Join("..", "..", "examples", "trajectory", "eval.yaml")})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var report inspect.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Validation.Valid || report.Validation.ExitCode != 0 {
		t.Fatalf("validation = %+v", report.Validation)
	}
	if report.Validation.Summary.Total != len(inspectCheckOrder) {
		t.Fatalf("checks = %d, want %d", report.Validation.Summary.Total, len(inspectCheckOrder))
	}
	if report.Environment.Config == nil || report.Environment.Config.Name != "trajectory" {
		t.Fatalf("config = %+v", report.Environment.Config)
	}
	if report.Environment.Benchmark == nil || report.Environment.Benchmark.Cases != 1 {
		t.Fatalf("benchmark = %+v", report.Environment.Benchmark)
	}
}

func TestInspectMCPAxis(t *testing.T) {
	ui.Init(true)
	cmd := newInspectCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--format", "json", "--offline", filepath.Join("..", "..", "examples", "mcp", "eval.yaml")})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var report inspect.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Environment.Config == nil || len(report.Environment.Config.MCPs) != 1 || report.Environment.Config.MCPs[0] != "memory" {
		t.Fatalf("mcps = %+v", report.Environment.Config)
	}
}

func TestInspectSARIFInvalidContractB(t *testing.T) {
	ui.Init(true)
	dir := t.TempDir()
	path := filepath.Join(dir, "eval.yaml")
	body := []byte("name: bad\nbenchmark:\n  cases:\n    - id: c\n      input: hi\n  scorers:\n    - ref: exact\nbase:\n  agent: missing\n")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	oldWD, _ := os.Getwd()
	_ = os.Chdir(dir)
	defer func() { _ = os.Chdir(oldWD) }()
	cmd := newInspectCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"--format", "sarif", "--offline", "eval.yaml"})
	err := cmd.Execute()
	exit, ok := err.(*ExitError)
	if !ok || exit.Code != 1 {
		t.Fatalf("err = %v", err)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				RuleIndex *int   `json:"ruleIndex"`
				Message   struct {
					Text string `json:"text"`
				} `json:"message"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(out.Bytes(), &log); err != nil {
		t.Fatalf("sarif: %v\n%s", err, out.String())
	}
	if log.Version != "2.1.0" || len(log.Runs) != 1 || len(log.Runs[0].Results) == 0 {
		t.Fatalf("sarif = %+v", log)
	}
	res := log.Runs[0].Results[0]
	if res.RuleID != "eval.schema" || res.Message.Text == "" || res.RuleIndex == nil || log.Runs[0].Tool.Driver.Rules[*res.RuleIndex].ID != res.RuleID {
		t.Fatalf("result = %+v", res)
	}
	if len(res.Locations) == 0 || res.Locations[0].PhysicalLocation.Region.StartLine < 1 {
		t.Fatalf("missing real startLine: %+v", res.Locations)
	}
	uri := res.Locations[0].PhysicalLocation.ArtifactLocation.URI
	if uri != "eval.yaml" {
		t.Fatalf("uri = %q", uri)
	}
}
