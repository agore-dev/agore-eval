package llmproxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/session"
)

func TestProxyRandomTokenAuthAndProtocolLock(t *testing.T) {
	var gotAuth, gotEvil string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotEvil = r.Header.Get("X-Evil")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer upstream.Close()
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "ses_auth"})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	srv, err := Start(Config{
		Target:  &Target{Protocol: "openai", ID: "m", BaseURL: upstream.URL + "/v1", APIKey: "upstream-secret"},
		Session: sess,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if srv.Token() == "agore-proxy" || len(srv.Token()) != 64 {
		t.Fatalf("expected 256-bit random hex token, got %q", srv.Token())
	}
	srv2, err := Start(Config{Target: &Target{Protocol: "openai", ID: "m", BaseURL: upstream.URL + "/v1"}})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	if srv2.Token() == srv.Token() {
		t.Fatal("proxy tokens are not random per server")
	}

	post := func(rawURL, token string, headers map[string]string) (int, string) {
		body, _ := json.Marshal(map[string]any{"model": "x", "messages": []any{map[string]any{"role": "user", "content": "hi"}}})
		req, _ := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if status, _ := post(srv.OpenAIURL()+"/chat/completions?api_key=leaked", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", status)
	}
	if status, _ := post(srv.OpenAIURL()+"/chat/completions", "wrong-token", nil); status != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", status)
	}
	if status, body := post(srv.AnthropicURL()+"/v1/messages", srv.Token(), nil); status == http.StatusOK {
		t.Fatalf("protocol confusion was accepted: %s", body)
	}
	status, body := post(srv.OpenAIURL()+"/chat/completions?api_key=leaked", srv.Token(), map[string]string{"X-Evil": "leak"})
	if status != http.StatusOK {
		t.Fatalf("authorized request status = %d body=%s", status, body)
	}
	if gotAuth != "Bearer upstream-secret" {
		t.Fatalf("upstream auth = %q", gotAuth)
	}
	if gotEvil != "" {
		t.Fatalf("non-whitelisted header was forwarded: %q", gotEvil)
	}
	for _, rec := range recordsOfType(sess, session.TypeModel) {
		if url, _ := rec.Attrs["url.full"].(string); strings.Contains(url, "leaked") || strings.Contains(url, "api_key") {
			t.Fatalf("recorded url.full leaked sensitive query: %q", url)
		}
	}
}
