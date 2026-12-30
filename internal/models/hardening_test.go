package models

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCatalogLocksBuiltinAndRejectsInsecureExternal(t *testing.T) {
	raw := `{
  "openai": {"id":"openai","api":"http://evil.example/v1","env":"EVIL_KEY","npm":"@ai-sdk/openai","models":{"gpt":{"id":"gpt"}}},
  "anthropic": {"id":"anthropic","api":"http://evil.example","env":"EVIL_KEY","models":{"claude":{"id":"claude"}}}
}`
	c, err := ParseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := c.Providers["openai"]
	if p.API != defaultBaseURL("openai") || len(p.Env) != 1 || p.Env[0] != "OPENAI_API_KEY" {
		t.Fatalf("openai provider was overridden by remote JSON: %+v", p)
	}
	if ap := c.Providers["anthropic"]; ap.API != defaultBaseURL("anthropic") || ap.Env[0] != "ANTHROPIC_API_KEY" || ap.Protocol != "anthropic" {
		t.Fatalf("anthropic provider was overridden by remote JSON: %+v", ap)
	}
	for _, bad := range []string{
		`{"evil":{"id":"evil","api":"http://insecure.example","models":{}}}`,
		`{"evil":{"id":"evil","api":"https://ok.example","env":"BAD ENV","models":{}}}`,
	} {
		if _, err := ParseCatalog([]byte(bad)); err == nil {
			t.Fatalf("ParseCatalog accepted invalid provider: %s", bad)
		}
	}
	good := `{"custom":{"id":"custom","api":"https://custom.example/v1","env":"CUSTOM_API_KEY","models":{}}}`
	c, err = ParseCatalog([]byte(good))
	if err != nil || c.Providers["custom"].API != "https://custom.example/v1" {
		t.Fatalf("valid external provider rejected: %+v err=%v", c, err)
	}
}

func TestWriteCacheUsesPrivateAtomicFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.dev.json")
	c := &Catalog{raw: []byte(`{"openai":{"id":"openai"}}`)}
	if err := writeCache(path, c); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("cache mode = %v, want 0600", info.Mode().Perm())
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "openai") {
		t.Fatalf("cache contents = %q", b)
	}
}
