// Package redact removes secrets and credential material from strings,
// structured attributes, and URLs before they are persisted or rendered.
package redact

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
)

const placeholder = "[REDACTED]"

var (
	mu      sync.RWMutex
	secrets = map[string]struct{}{}
)

// RegisterSecret adds a known runtime secret (for example a model API key or
// a per-run proxy token) to the exact-match redaction list.
func RegisterSecret(secret string) {
	secret = strings.TrimSpace(secret)
	if len(secret) < 4 {
		return
	}
	mu.Lock()
	secrets[secret] = struct{}{}
	mu.Unlock()
}

// Register is an alias for RegisterSecret.
func Register(secret string) { RegisterSecret(secret) }

func registered() []string {
	mu.RLock()
	out := make([]string, 0, len(secrets))
	for s := range secrets {
		out = append(out, s)
	}
	mu.RUnlock()
	// Replace longer secrets first so a shorter secret cannot partially
	// mangle a longer one.
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

var patterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{6,}`), "Bearer " + placeholder},
	{regexp.MustCompile(`sk-(?:ant-|proj-)?[A-Za-z0-9_-]{8,}`), placeholder},
	{regexp.MustCompile(`AIza[0-9A-Za-z_-]{20,}`), placeholder},
	{regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{16,}`), placeholder},
	{regexp.MustCompile(`github_pat_[A-Za-z0-9_]{16,}`), placeholder},
	{regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`), placeholder},
	{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), placeholder},
	{regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), placeholder},
	{regexp.MustCompile(`://[^/\s:@]+:[^/\s@]*@`), "://" + placeholder + "@"},
}

// Redact replaces registered secrets, common credential prefixes, bearer
// tokens, JWTs, and URL userinfo with a placeholder.
func Redact(s string) string {
	if s == "" {
		return s
	}
	for _, secret := range registered() {
		if strings.Contains(s, secret) {
			s = strings.ReplaceAll(s, secret, placeholder)
		}
	}
	for _, p := range patterns {
		s = p.re.ReplaceAllString(s, p.repl)
	}
	return s
}

// String is an alias for Redact.
func String(s string) string { return Redact(s) }

// Bytes redacts a byte payload.
func Bytes(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	return []byte(Redact(string(b)))
}

func sensitiveQueryKey(key string) bool {
	norm := strings.ToUpper(strings.NewReplacer("-", "", "_", "", ".", "").Replace(key))
	for _, token := range []string{"KEY", "TOKEN", "SECRET", "AUTH", "PASS", "PWD", "CRED", "BEARER", "COOKIE", "SESSION", "PRIVATE", "SIGN", "JWT"} {
		if strings.Contains(norm, token) {
			return true
		}
	}
	return false
}

// SanitizeURL strips URL userinfo and sensitive query parameters.
func SanitizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Redact(raw)
	}
	if u.User != nil {
		u.User = nil
	}
	if u.RawQuery != "" {
		q := u.Query()
		changed := false
		for key := range q {
			if sensitiveQueryKey(key) {
				q.Del(key)
				changed = true
			}
		}
		if changed {
			u.RawQuery = q.Encode()
		}
	}
	return Redact(u.String())
}

// Value recursively redacts strings in JSON-like values without mutating the
// input maps or slices.
func Value(v any) any {
	switch t := v.(type) {
	case string:
		return Redact(t)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = Value(t[i])
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i := range t {
			out[i] = Redact(t[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = Value(val)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(t))
		for k, val := range t {
			out[k] = Redact(val)
		}
		return out
	default:
		return v
	}
}
