package mcpgateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/agore-dev/agore-eval/internal/procgroup"
)

func TestGatewayTokenBoundToSession(t *testing.T) {
	a := newSession(t)
	b := newSession(t)
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	ep.RegisterSession("case-a", a)
	ep.RegisterSession("case-b", b)
	urlA := ep.SessionURL("case-a")
	parsed, err := url.Parse(urlA)
	if err != nil {
		t.Fatal(err)
	}
	tokenA := parsed.Query().Get("token")
	if tokenA == "" {
		t.Fatal("session URL missing token")
	}
	post := func(endpoint string) int {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "set_value", "arguments": map[string]any{"value": "x"}}})
		resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
		return resp.StatusCode
	}
	if status := post(ep.baseURL()); status != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d", status)
	}
	if status := post(ep.baseURL() + "?session=case-b&token=" + url.QueryEscape(tokenA)); status != http.StatusUnauthorized {
		t.Fatalf("token from case-a accepted for case-b: %d", status)
	}
	if status := post(urlA); status != http.StatusOK {
		t.Fatalf("valid session token status = %d", status)
	}
}

func TestGatewayConcurrentCallsAndBoundedStderr(t *testing.T) {
	sess := newSession(t)
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: t.TempDir(),
		Session:   sess,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	endpoint := ep.URL()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": "tools/call", "params": map[string]any{"name": "set_value", "arguments": map[string]any{"value": "v"}}})
			resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				errs <- io.ErrUnexpectedEOF
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	be := &stdioBackend{stderr: procgroup.NewBuffer(1024)}
	w := lockedWriter{&be.stderrMu, be.stderr}
	if _, err := w.Write(bytes.Repeat([]byte("e"), 5000)); err != nil {
		t.Fatal(err)
	}
	if got := len(be.stderr.String()); got != 1024 {
		t.Fatalf("stderr buffer size = %d, want bounded 1024", got)
	}
}
