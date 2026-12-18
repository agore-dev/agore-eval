package action

import (
	"os"
	"path/filepath"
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
		} `yaml:"outputs"`
		Runs struct {
			Using string `yaml:"using"`
			Main  string `yaml:"main"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse action.yml: %v", err)
	}
	if manifest.Name != "agore-eval" || manifest.Description == "" {
		t.Fatalf("unexpected action metadata: name=%q description=%q", manifest.Name, manifest.Description)
	}
	if manifest.Runs.Using != "node24" {
		t.Fatalf("runs.using = %q, want node24", manifest.Runs.Using)
	}
	if manifest.Runs.Main != "action/dist/index.cjs" {
		t.Fatalf("runs.main = %q, want action/dist/index.cjs", manifest.Runs.Main)
	}
	wantDefaults := map[string]string{
		"version":      "latest",
		"command":      "eval",
		"evaluation":   "eval.yaml",
		"out":          "runs",
		"run":          "latest",
		"format":       "",
		"output":       "",
		"policy":       ".agore/gate.yaml",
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
		if !ok || output.Description == "" {
			t.Fatalf("invalid output %q: %+v", name, output)
		}
	}
	for _, path := range []string{
		"action/package.json",
		"action/pnpm-lock.yaml",
		"action/tsconfig.json",
		"action/src/main.ts",
		"action/dist/index.cjs",
	} {
		info, err := os.Stat(filepath.Join(root, path))
		if err != nil || info.IsDir() {
			t.Fatalf("missing action file %s: %v", path, err)
		}
	}
}
