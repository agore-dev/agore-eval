package redact

import (
	"strings"
	"testing"
)

func TestRedactKnownAndPatternSecrets(t *testing.T) {
	RegisterSecret("runtime-secret-value-123")
	got := Redact("a runtime-secret-value-123 b sk-abcdefghijklmnop Bearer abcdef123456")
	for _, leaked := range []string{"runtime-secret-value-123", "sk-abcdefghijklmnop", "abcdef123456"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("redacted text still contains %q: %s", leaked, got)
		}
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("missing placeholder: %s", got)
	}
}

func TestSanitizeURLStripsUserinfoAndSensitiveQuery(t *testing.T) {
	got := SanitizeURL("https://user:pass@example.com/v1/chat?api_key=secret&safe=1&token=abc")
	for _, bad := range []string{"user:pass", "secret", "token=abc"} {
		if strings.Contains(got, bad) {
			t.Fatalf("sanitized URL contains %q: %s", bad, got)
		}
	}
	if !strings.Contains(got, "https://example.com/v1/chat") || !strings.Contains(got, "safe=1") {
		t.Fatalf("sanitized URL lost safe parts: %s", got)
	}
}

func TestValueDeepCopies(t *testing.T) {
	in := map[string]any{"nested": map[string]any{"k": "sk-abcdefghijklmnop"}}
	out := Value(in).(map[string]any)
	if in["nested"].(map[string]any)["k"] != "sk-abcdefghijklmnop" {
		t.Fatal("Value mutated input")
	}
	if out["nested"].(map[string]any)["k"] != "[REDACTED]" {
		t.Fatalf("out = %+v", out)
	}
}
