package action

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestActionManifest(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Inputs      map[string]struct {
			Description string `yaml:"description"`
			Required    bool   `yaml:"required"`
			Default     string `yaml:"default"`
		} `yaml:"inputs"`
		Outputs map[string]struct {
			Description string `yaml:"description"`
			Value       string `yaml:"value"`
		} `yaml:"outputs"`
		Runs struct {
			Using string `yaml:"using"`
			Steps []struct {
				Name  string            `yaml:"name"`
				ID    string            `yaml:"id"`
				Uses  string            `yaml:"uses"`
				Shell string            `yaml:"shell"`
				Run   string            `yaml:"run"`
				Env   map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse action.yml: %v", err)
	}
	if manifest.Name != "agore-eval" {
		t.Fatalf("name = %q", manifest.Name)
	}
	if manifest.Runs.Using != "composite" {
		t.Fatalf("runs.using = %q", manifest.Runs.Using)
	}
	wantDefaults := map[string]string{
		"version":    "latest",
		"command":    "eval",
		"evaluation": "eval.yaml",
		"out":        "runs",
		"run":        "latest",
		"format":     "",
		"output":     "",
		"policy":     ".agore/gate.yaml",
		"quiet":        "true",
		"summary":      "true",
		"github-token": "",
		"args":         "",
	}
	for name, want := range wantDefaults {
		input, ok := manifest.Inputs[name]
		if !ok {
			t.Fatalf("missing input %q", name)
		}
		if input.Description == "" {
			t.Fatalf("input %q has no description", name)
		}
		if input.Default != want {
			t.Fatalf("input %q default = %q, want %q", name, input.Default, want)
		}
	}
	for _, name := range []string{"version", "bin", "run-id", "run-dir"} {
		output, ok := manifest.Outputs[name]
		if !ok || output.Description == "" || output.Value == "" {
			t.Fatalf("invalid output %q: %+v", name, output)
		}
	}
	if len(manifest.Runs.Steps) != 2 {
		t.Fatalf("steps = %d, want 2", len(manifest.Runs.Steps))
	}
	installStep := manifest.Runs.Steps[0]
	if installStep.ID != "install" || installStep.Shell != "bash" {
		t.Fatalf("install step = %+v", installStep)
	}
	if installStep.Env["AGORE_EVAL_VERSION"] != "${{ inputs.version }}" {
		t.Fatalf("install step does not pass inputs.version: %+v", installStep.Env)
	}
	if installStep.Env["AGORE_EVAL_ACTION_PATH"] != "${{ github.action_path }}" {
		t.Fatalf("install step action path = %+v", installStep.Env)
	}
	runStep := manifest.Runs.Steps[1]
	if runStep.ID != "run" || runStep.Shell != "bash" {
		t.Fatalf("run step = %+v", runStep)
	}
	wantRunEnv := map[string]string{
		"AGORE_EVAL_BIN":        "${{ steps.install.outputs.bin }}",
		"AGORE_EVAL_COMMAND":    "${{ inputs.command }}",
		"AGORE_EVAL_EVALUATION": "${{ inputs.evaluation }}",
		"AGORE_EVAL_OUT":        "${{ inputs.out }}",
		"AGORE_EVAL_RUN":        "${{ inputs.run }}",
		"AGORE_EVAL_FORMAT":     "${{ inputs.format }}",
		"AGORE_EVAL_OUTPUT":     "${{ inputs.output }}",
		"AGORE_EVAL_POLICY":     "${{ inputs.policy }}",
		"AGORE_EVAL_QUIET":        "${{ inputs.quiet }}",
		"AGORE_EVAL_SUMMARY":      "${{ inputs.summary }}",
		"AGORE_EVAL_GITHUB_TOKEN": "${{ inputs['github-token'] }}",
		"AGORE_EVAL_ARGS":         "${{ inputs.args }}",
	}
	for key, want := range wantRunEnv {
		if got := runStep.Env[key]; got != want {
			t.Fatalf("run step env %s = %q, want %q", key, got, want)
		}
	}
	for _, script := range []string{
		filepath.Join(root, "scripts", "action", "install.sh"),
		filepath.Join(root, "scripts", "action", "run.sh"),
	} {
		info, err := os.Stat(script)
		if err != nil || info.IsDir() {
			t.Fatalf("missing action script %s: %v", script, err)
		}
	}
}

func TestInstallScriptDownloadsAndVerifies(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("installer supports Linux and macOS")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("installer supports amd64 and arm64")
	}
	root := repoRoot(t)
	script := "#!/usr/bin/env bash\nif [ \"${1:-}\" = \"version\" ]; then echo \"agore-eval 9.9.9 (commit test, built test)\"; else echo \"fake agore-eval $*\"; fi\n"
	archive := tarGz(t, "agore-eval", []byte(script))
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])
	asset := "agore-eval_9.9.9_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"

	newServer := func(checksumLine string) *httptest.Server {
		mux := http.NewServeMux()
		mux.HandleFunc("/v9.9.9/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(checksumLine + "  " + asset + "\n"))
		})
		mux.HandleFunc("/v9.9.9/"+asset, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(archive)
		})
		return httptest.NewServer(mux)
	}

	t.Run("verified install", func(t *testing.T) {
		srv := newServer(checksum)
		defer srv.Close()
		tmp := t.TempDir()
		outFile := filepath.Join(tmp, "github-output")
		pathFile := filepath.Join(tmp, "github-path")
		cmd := exec.Command("bash", filepath.Join(root, "scripts", "action", "install.sh"))
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"AGORE_EVAL_VERSION=v9.9.9",
			"AGORE_EVAL_RELEASE_BASE_URL="+srv.URL,
			"RUNNER_TEMP="+filepath.Join(tmp, "tool"),
			"GITHUB_OUTPUT="+outFile,
			"GITHUB_PATH="+pathFile,
		)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("install.sh failed: %v\n%s", err, output)
		}
		outputs := parseKeyValues(t, outFile)
		if outputs["version"] != "v9.9.9" {
			t.Fatalf("version output = %q", outputs["version"])
		}
		if outputs["bin"] == "" {
			t.Fatal("missing bin output")
		}
		if got := parsedVersion(t, outputs["bin"]); !strings.Contains(got, "agore-eval 9.9.9") {
			t.Fatalf("binary version = %q", got)
		}
		installed, err := os.ReadFile(pathFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(installed), filepath.Dir(outputs["bin"])) {
			t.Fatalf("GITHUB_PATH = %q", installed)
		}
	})

	t.Run("checksum mismatch", func(t *testing.T) {
		srv := newServer(strings.Repeat("0", 64))
		defer srv.Close()
		tmp := t.TempDir()
		outFile := filepath.Join(tmp, "github-output")
		cmd := exec.Command("bash", filepath.Join(root, "scripts", "action", "install.sh"))
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"AGORE_EVAL_VERSION=v9.9.9",
			"AGORE_EVAL_RELEASE_BASE_URL="+srv.URL,
			"RUNNER_TEMP="+filepath.Join(tmp, "tool"),
			"GITHUB_OUTPUT="+outFile,
			"GITHUB_PATH="+filepath.Join(tmp, "github-path"),
		)
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("install.sh unexpectedly succeeded:\n%s", output)
		}
		if !strings.Contains(string(output), "checksum mismatch") {
			t.Fatalf("output = %s", output)
		}
		if _, err := os.Stat(outFile); !os.IsNotExist(err) {
			t.Fatalf("GITHUB_OUTPUT should not be written on failure")
		}
	})
}

func TestInstallScriptRejectsInvalidVersion(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("installer supports Linux and macOS")
	}
	root := repoRoot(t)
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "action", "install.sh"))
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "AGORE_EVAL_VERSION=nightly")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "invalid version") {
		t.Fatalf("err = %v, output = %s", err, output)
	}
}

func TestRunScriptEvalOutputsAndSummary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner scripts use bash")
	}
	root := repoRoot(t)
	work := t.TempDir()
	fakeBin := writeFakeBinary(t)
	logFile := filepath.Join(work, "invocations.log")
	outFile := filepath.Join(work, "github-output")
	summaryFile := filepath.Join(work, "github-summary")
	env := map[string]string{
		"AGORE_EVAL_BIN":        fakeBin,
		"AGORE_EVAL_COMMAND":    "eval",
		"AGORE_EVAL_EVALUATION": "eval.yaml",
		"AGORE_EVAL_OUT":        "runs-fake",
		"AGORE_EVAL_QUIET":      "true",
		"AGORE_EVAL_SUMMARY":    "true",
		"AGORE_EVAL_ARGS":       "--trials 2 --filter smoke",
		"GITHUB_OUTPUT":         outFile,
		"GITHUB_STEP_SUMMARY":   summaryFile,
		"FAKE_LOG":              logFile,
		"FAKE_ROOT":             work,
	}
	if err := runScript(root, work, env); err != nil {
		t.Fatalf("run.sh failed: %v", err)
	}
	invocations := readLines(t, logFile)
	if len(invocations) != 3 {
		t.Fatalf("invocations = %q", invocations)
	}
	wantFirst := "--no-color --out runs-fake eval eval.yaml --quiet --trials 2 --filter smoke"
	if invocations[0] != wantFirst {
		t.Fatalf("first invocation = %q, want %q", invocations[0], wantFirst)
	}
	if invocations[1] != "--no-color --out runs-fake report latest --format json" {
		t.Fatalf("resolve invocation = %q", invocations[1])
	}
	if invocations[2] != "--no-color --out runs-fake report run_test --format md" {
		t.Fatalf("summary invocation = %q", invocations[2])
	}
	outputs := parseKeyValues(t, outFile)
	if outputs["run-id"] != "run_test" {
		t.Fatalf("run-id = %q", outputs["run-id"])
	}
	wantDir := filepath.Join(work, "runs-fake", "run_test")
	if outputs["run-dir"] != wantDir {
		t.Fatalf("run-dir = %q, want %q", outputs["run-dir"], wantDir)
	}
	summary, err := os.ReadFile(summaryFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "# Fake report") {
		t.Fatalf("step summary = %q", summary)
	}
}

func TestRunScriptCommandMapping(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner scripts use bash")
	}
	root := repoRoot(t)
	fakeBin := writeFakeBinary(t)
	cases := []struct {
		name    string
		env     map[string]string
		want    []string
		runID   string
		summary string
	}{
		{
			name: "inspect",
			env: map[string]string{
				"AGORE_EVAL_COMMAND":    "inspect",
				"AGORE_EVAL_EVALUATION": "custom.yaml",
				"AGORE_EVAL_FORMAT":     "sarif",
				"AGORE_EVAL_OUTPUT":     "out.sarif",
				"AGORE_EVAL_ARGS":       "--strict --offline",
			},
			want: []string{"--no-color inspect custom.yaml --format sarif --output out.sarif --strict --offline"},
		},
		{
			name: "report",
			env: map[string]string{
				"AGORE_EVAL_COMMAND": "report",
				"AGORE_EVAL_OUT":     "eval-out",
				"AGORE_EVAL_RUN":     "run_123",
				"AGORE_EVAL_FORMAT":  "junit",
				"AGORE_EVAL_OUTPUT":  "report.xml",
			},
			// First call renders the requested report; the second resolves run outputs.
			want: []string{
				"--no-color --out eval-out report run_123 --format junit --output report.xml",
				"--no-color --out eval-out report run_123 --format json",
			},
			runID: "run_test",
		},
		{
			name: "ci gate",
			env: map[string]string{
				"AGORE_EVAL_COMMAND": "ci-gate",
				"AGORE_EVAL_OUT":     "eval-out",
				"AGORE_EVAL_POLICY":  ".agore/custom.yaml",
				"AGORE_EVAL_FORMAT":  "json",
				"AGORE_EVAL_ARGS":    "--check-name smoke",
			},
			want: []string{"--no-color ci gate --out eval-out --policy .agore/custom.yaml --format json --check-name smoke"},
		},
		{
			name: "ci comment",
			env: map[string]string{
				"AGORE_EVAL_COMMAND": "ci-comment",
				"AGORE_EVAL_OUT":     "eval-out",
				"AGORE_EVAL_OUTPUT":  "comment.md",
			},
			want: []string{"--no-color ci comment --out eval-out --output comment.md"},
		},
		{
			name: "version",
			env:  map[string]string{"AGORE_EVAL_COMMAND": "version"},
			want: []string{"--no-color version"},
		},
		{
			name: "none installs only",
			env:  map[string]string{"AGORE_EVAL_COMMAND": "none", "AGORE_EVAL_ARGS": "--ignored"},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			logFile := filepath.Join(work, "invocations.log")
			outFile := filepath.Join(work, "github-output")
			env := map[string]string{
				"AGORE_EVAL_BIN":     fakeBin,
				"AGORE_EVAL_SUMMARY": "false",
				"GITHUB_OUTPUT":      outFile,
				"FAKE_LOG":           logFile,
				"FAKE_ROOT":          work,
			}
			for k, v := range tc.env {
				env[k] = v
			}
			if err := runScript(root, work, env); err != nil {
				t.Fatalf("run.sh failed: %v", err)
			}
			var got []string
			if _, err := os.Stat(logFile); err == nil {
				got = readLines(t, logFile)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("invocations = %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("invocation %d = %q, want %q", i, got[i], tc.want[i])
				}
			}
			outputs := parseKeyValues(t, outFile)
			if outputs["run-id"] != tc.runID {
				t.Fatalf("run-id = %q, want %q", outputs["run-id"], tc.runID)
			}
		})
	}
}

func TestRunScriptQuietFalseAndFailurePropagation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner scripts use bash")
	}
	root := repoRoot(t)
	work := t.TempDir()
	fakeBin := writeFakeBinary(t)
	logFile := filepath.Join(work, "invocations.log")
	outFile := filepath.Join(work, "github-output")
	env := map[string]string{
		"AGORE_EVAL_BIN":     fakeBin,
		"AGORE_EVAL_COMMAND": "eval",
		"AGORE_EVAL_QUIET":   "false",
		"AGORE_EVAL_SUMMARY": "false",
		"GITHUB_OUTPUT":      outFile,
		"FAKE_LOG":           logFile,
		"FAKE_ROOT":          work,
		"FAKE_FAIL_CODE":     "7",
	}
	err := runScript(root, work, env)
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 7 {
		t.Fatalf("err = %v, want exit code 7", err)
	}
	invocations := readLines(t, logFile)
	if len(invocations) != 1 {
		t.Fatalf("invocations = %q", invocations)
	}
	if strings.Contains(invocations[0], "--quiet") {
		t.Fatalf("quiet=false still passed --quiet: %q", invocations[0])
	}
	if !strings.Contains(invocations[0], "--out runs eval eval.yaml") {
		t.Fatalf("unexpected invocation: %q", invocations[0])
	}
	outputs := parseKeyValues(t, outFile)
	if outputs["run-id"] != "" || outputs["run-dir"] != "" {
		t.Fatalf("failed eval should not emit run outputs: %q", outputs)
	}
}

func TestRunScriptExportsGitHubToken(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner scripts use bash")
	}
	root := repoRoot(t)
	work := t.TempDir()
	fakeBin := writeFakeBinary(t)
	tokenLog := filepath.Join(work, "token.log")
	if err := runScript(root, work, map[string]string{
		"AGORE_EVAL_BIN":          fakeBin,
		"AGORE_EVAL_COMMAND":      "version",
		"AGORE_EVAL_GITHUB_TOKEN": "test-token",
		"FAKE_LOG":                filepath.Join(work, "invocations.log"),
		"FAKE_TOKEN_LOG":          tokenLog,
		"GITHUB_OUTPUT":           filepath.Join(work, "github-output"),
	}); err != nil {
		t.Fatalf("run.sh failed: %v", err)
	}
	data, err := os.ReadFile(tokenLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "test-token" {
		t.Fatalf("GITHUB_TOKEN = %q", data)
	}
}

func TestRunScriptRejectsUnknownCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runner scripts use bash")
	}
	root := repoRoot(t)
	work := t.TempDir()
	fakeBin := writeFakeBinary(t)
	err := runScript(root, work, map[string]string{
		"AGORE_EVAL_BIN":     fakeBin,
		"AGORE_EVAL_COMMAND": "bogus",
	})
	if err == nil {
		t.Fatal("expected unknown command to fail")
	}
}

func writeFakeBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "agore-eval")
	script := `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "$FAKE_LOG"
if [ -n "${FAKE_TOKEN_LOG:-}" ]; then printf '%s\n' "${GITHUB_TOKEN:-}" >> "$FAKE_TOKEN_LOG"; fi
args=" $* "
case "$args" in
  *" eval "*)
    mkdir -p "$FAKE_ROOT/runs-fake/run_test"
    printf '<html></html>\n' > "$FAKE_ROOT/runs-fake/run_test/report.html"
    if [ -n "${FAKE_FAIL_CODE:-}" ]; then exit "$FAKE_FAIL_CODE"; fi
    echo "fake eval complete"
    ;;
  *" report "*" --format json "*)
    printf '{\n  "run": {\n    "id": "run_test"\n  }\n}\n'
    ;;
  *" report "*" --format md "*)
    printf '# Fake report\n'
    ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func runScript(root, work string, env map[string]string) error {
	cmd := exec.Command("bash", filepath.Join(root, "scripts", "action", "run.sh"))
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "AGORE_EVAL_ACTION_PATH="+root)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	_, err := cmd.CombinedOutput()
	return err
}

func parseKeyValues(t *testing.T, path string) map[string]string {
	t.Helper()
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out
		}
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("malformed output line %q", line)
		}
		out[key] = value
	}
	return out
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func parsedVersion(t *testing.T, bin string) string {
	t.Helper()
	out, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("run %s version: %v\n%s", bin, err, out)
	}
	return string(out)
}

func tarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
