package models

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const modelsDevURL = "https://models.dev/api.json"
const cacheTTL = 24 * time.Hour
const maxCatalogBytes = 32 << 20

var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type Provider struct {
	ID, Name, API, NPM, Protocol string
	Env                          []string
}
type Model struct {
	Provider, ID, Name, CanonicalID string
	LimitContext, LimitOutput       int
	CostInput, CostOutput           float64
	ToolCall, Structured, Reasoning bool
}
type Catalog struct {
	Providers map[string]Provider
	Models    map[string]Model
	FetchedAt time.Time
	raw       []byte
}
type stringList []string

func (s *stringList) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*s = []string{one}
		return nil
	}
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*s = list
	return nil
}

type rawProvider struct {
	ID, Name, API, NPM string
	Env                stringList                 `json:"env"`
	Models             map[string]json.RawMessage `json:"models"`
}
type rawModel struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	CanonicalModelID string `json:"canonical_model_id"`
	Limit            struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Cost struct {
		Input  float64 `json:"input"`
		Output float64 `json:"output"`
	} `json:"cost"`
	ToolCall         bool `json:"tool_call"`
	StructuredOutput bool `json:"structured_output"`
	Reasoning        bool `json:"reasoning"`
}

var mu, loadMu sync.Mutex
var cache *Catalog

func Load(ctx context.Context) (*Catalog, error) {
	if c := cachedFresh(); c != nil {
		return c, nil
	}
	loadMu.Lock()
	defer loadMu.Unlock()
	if c := cachedFresh(); c != nil {
		return c, nil
	}
	fetched, err := Fetch(ctx)
	if err != nil {
		if p, e := cachePath(); e == nil {
			if disk, de := readCache(p); de == nil {
				setCache(disk)
				return disk, nil
			}
		}
		return nil, err
	}
	if p, e := cachePath(); e == nil {
		_ = writeCache(p, fetched)
	}
	setCache(fetched)
	return fetched, nil
}
func cachedFresh() *Catalog {
	mu.Lock()
	c := cache
	mu.Unlock()
	if c != nil && time.Since(c.FetchedAt) < cacheTTL {
		return c
	}
	p, _ := cachePath()
	if p == "" {
		return nil
	}
	if disk, err := readCache(p); err == nil && time.Since(disk.FetchedAt) < cacheTTL {
		setCache(disk)
		return disk
	}
	return nil
}
func setCache(c *Catalog) { mu.Lock(); cache = c; mu.Unlock() }
func Refresh(ctx context.Context) (*Catalog, error) {
	c, err := Fetch(ctx)
	if err != nil {
		return nil, err
	}
	if p, e := cachePath(); e == nil {
		_ = writeCache(p, c)
	}
	setCache(c)
	return c, nil
}
func LoadCached() (*Catalog, bool, error) {
	p, err := cachePath()
	if err != nil {
		return nil, false, err
	}
	c, err := readCache(p)
	if err != nil {
		return nil, false, err
	}
	setCache(c)
	return c, time.Since(c.FetchedAt) >= cacheTTL, nil
}
func Fetch(ctx context.Context) (*Catalog, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsDevURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("models.dev HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read models.dev: %w", err)
	}
	if len(b) > maxCatalogBytes {
		return nil, fmt.Errorf("models.dev response exceeds %d bytes", maxCatalogBytes)
	}
	return ParseCatalog(b)
}
func ParseCatalog(raw []byte) (*Catalog, error) {
	c := &Catalog{Providers: map[string]Provider{}, Models: map[string]Model{}, FetchedAt: time.Now().UTC(), raw: append([]byte(nil), raw...)}
	var providers map[string]rawProvider
	if err := json.Unmarshal(raw, &providers); err != nil {
		return nil, err
	}
	for pid, p := range providers {
		id := p.ID
		if id == "" {
			id = pid
		}
		proto := protocolFromNPM(p.NPM)
		if builtin := defaultBaseURL(id); builtin != "" {
			// Built-in well-known providers always keep their pinned endpoint,
			// API-key environment variable, and protocol regardless of remote data.
			api := builtin
			env := []string{}
			if e := defaultAPIKeyEnv(id); e != "" {
				env = append(env, e)
			}
			if bp := protocolFromProvider(id); bp != "" {
				proto = bp
			}
			c.Providers[id] = Provider{ID: id, Name: p.Name, API: api, Env: env, NPM: p.NPM, Protocol: proto}
		} else {
			if proto == "" {
				proto = protocolFromProvider(id)
			}
			api := p.API
			if api != "" {
				u, err := url.Parse(api)
				if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
					return nil, fmt.Errorf("provider %q: api must be an https:// URL", id)
				}
			}
			for _, e := range p.Env {
				if !envNameRE.MatchString(e) {
					return nil, fmt.Errorf("provider %q: invalid env name %q", id, e)
				}
			}
			c.Providers[id] = Provider{ID: id, Name: p.Name, API: api, Env: append([]string(nil), p.Env...), NPM: p.NPM, Protocol: proto}
		}
		for mid, rb := range p.Models {
			var m rawModel
			if json.Unmarshal(rb, &m) != nil {
				continue
			}
			modelID := m.ID
			if modelID == "" {
				modelID = mid
			}
			c.Models[id+"/"+modelID] = Model{Provider: id, ID: modelID, Name: m.Name, CanonicalID: m.CanonicalModelID,
				LimitContext: m.Limit.Context, LimitOutput: m.Limit.Output, CostInput: m.Cost.Input, CostOutput: m.Cost.Output,
				ToolCall: m.ToolCall, Structured: m.StructuredOutput, Reasoning: m.Reasoning}
		}
	}
	return c, nil
}
func protocolFromNPM(npm string) string {
	switch {
	case strings.Contains(npm, "anthropic"):
		return "anthropic"
	case strings.Contains(npm, "google"):
		return "google"
	case strings.Contains(npm, "openai"), strings.Contains(npm, "openrouter"), strings.Contains(npm, "groq"), strings.Contains(npm, "xai"), strings.Contains(npm, "mistral"):
		return "openai"
	}
	return ""
}
func protocolFromProvider(id string) string {
	switch id {
	case "anthropic":
		return "anthropic"
	case "google":
		return "google"
	case "openai", "groq", "xai", "mistral", "openrouter", "deepseek", "zhipuai", "zai":
		return "openai"
	}
	return ""
}
func defaultBaseURL(id string) string {
	switch id {
	case "openai":
		return "https://api.openai.com/v1"
	case "anthropic":
		return "https://api.anthropic.com"
	case "google":
		return "https://generativelanguage.googleapis.com"
	case "groq":
		return "https://api.groq.com/openai/v1"
	case "xai":
		return "https://api.x.ai/v1"
	case "mistral":
		return "https://api.mistral.ai/v1"
	case "openrouter":
		return "https://openrouter.ai/api/v1"
	case "deepseek":
		return "https://api.deepseek.com"
	case "zhipuai":
		return "https://open.bigmodel.cn/api/paas/v4"
	case "zai":
		return "https://api.z.ai/api/paas/v4"
	}
	return ""
}
func defaultAPIKeyEnv(id string) string {
	switch id {
	case "openai":
		return "OPENAI_API_KEY"
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "google":
		return "GEMINI_API_KEY"
	case "groq":
		return "GROQ_API_KEY"
	case "xai":
		return "XAI_API_KEY"
	case "mistral":
		return "MISTRAL_API_KEY"
	case "openrouter":
		return "OPENROUTER_API_KEY"
	case "deepseek":
		return "DEEPSEEK_API_KEY"
	case "zhipuai":
		return "ZHIPUAI_API_KEY"
	case "zai":
		return "ZAI_API_KEY"
	}
	return ""
}

// DefaultProtocolAPIKeyEnvs returns the canonical API key environment
// variable names for a protocol, in lookup order. Subject models and LLM
// judges share this mapping so both sides resolve provider credentials the
// same way.
func DefaultProtocolAPIKeyEnvs(protocol string) []string {
	switch normalizeProtocol(protocol) {
	case "openai":
		return []string{"OPENAI_API_KEY"}
	case "anthropic":
		return []string{"ANTHROPIC_API_KEY"}
	case "google":
		return []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"}
	}
	return nil
}

func normalizeProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "openai", "openai-compatible", "openai_compatible", "chat":
		return "openai"
	case "anthropic", "claude":
		return "anthropic"
	case "google", "gemini", "google-generative-ai":
		return "google"
	}
	return strings.ToLower(strings.TrimSpace(p))
}

// ResolveAPIKey resolves a model API key from an explicit env var first and
// then the protocol's default env var list.
func ResolveAPIKey(envName, protocol string) string {
	if envName = strings.TrimSpace(envName); envName != "" {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			return v
		}
	}
	for _, name := range DefaultProtocolAPIKeyEnvs(protocol) {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

type Params struct {
	Temperature *float64
	MaxTokens   int
	Extra       map[string]any
}
type Limits struct{ Context, Output int }
type Cost struct{ Input, Output float64 }
type Spec struct {
	Ref, Provider, ID, BaseURL, Protocol, APIKeyEnv string
	Headers                                         map[string]string
	Params                                          Params
	Limits                                          Limits
	Cost                                            Cost
}
type Resolved struct {
	Provider, ID, Ref, Name, BaseURL, Protocol, APIKeyEnv string
	Headers                                               map[string]string
	Params                                                Params
	Limits                                                Limits
	Cost                                                  Cost
	RequestTimeoutS                                       int
	RateLimit                                             config.ModelRateLimit
	Retry                                                 config.RetryConfig
}

func ResolveModel(catalog *Catalog, m *config.Model) (*Resolved, error) {
	if m == nil {
		return nil, fmt.Errorf("model is not defined")
	}
	if strings.EqualFold(m.Protocol, "mock") {
		return &Resolved{Provider: "mock", ID: "mock", Name: "mock", Protocol: "mock", Params: Params{Temperature: m.Params.Temperature, MaxTokens: m.Params.MaxTokens, Extra: m.Params.Extra},
			Limits: Limits{m.Limits.Context, m.Limits.Output}, Cost: Cost{m.Cost.Input, m.Cost.Output}, RequestTimeoutS: m.RequestTimeoutS, RateLimit: m.RateLimit, Retry: m.Retry}, nil
	}
	r, err := catalog.Resolve(Spec{Ref: m.Ref, Provider: m.Provider, ID: m.ID, BaseURL: m.BaseURL, Protocol: m.Protocol, APIKeyEnv: m.APIKeyEnv, Headers: m.Headers,
		Params: Params{Temperature: m.Params.Temperature, MaxTokens: m.Params.MaxTokens, Extra: m.Params.Extra}, Limits: Limits{m.Limits.Context, m.Limits.Output}, Cost: Cost{m.Cost.Input, m.Cost.Output}})
	if err != nil {
		return nil, err
	}
	r.RequestTimeoutS, r.RateLimit, r.Retry = m.RequestTimeoutS, m.RateLimit, m.Retry
	return r, nil
}
func ResolveRef(catalog *Catalog, ref string) (*Resolved, error) {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "models.dev:")
	provider, id, ok := strings.Cut(ref, "/")
	if !ok {
		provider, id = "", ref
		if catalog != nil {
			if m, found := catalog.Lookup(ref); found {
				provider, id = m.Provider, m.ID
			}
		}
	}
	if provider == "" {
		provider = "openai"
	}
	return catalog.Resolve(Spec{Provider: provider, ID: id})
}
func (c *Catalog) Resolve(spec Spec) (*Resolved, error) {
	r := &Resolved{Provider: spec.Provider, ID: spec.ID, BaseURL: spec.BaseURL, Protocol: spec.Protocol, APIKeyEnv: spec.APIKeyEnv, Headers: map[string]string{},
		Params: spec.Params, Limits: spec.Limits, Cost: spec.Cost}
	cp := spec.Provider
	if strings.HasPrefix(spec.Ref, "models.dev:") {
		rest := strings.TrimPrefix(spec.Ref, "models.dev:")
		p, id, ok := strings.Cut(rest, "/")
		if !ok || p == "" || id == "" {
			return nil, fmt.Errorf("invalid models.dev ref %q (want provider/model)", spec.Ref)
		}
		r.Provider, r.ID, cp = p, id, p
	} else if spec.Ref != "" && r.Provider == "" && r.ID == "" {
		if p, id, ok := strings.Cut(strings.TrimPrefix(spec.Ref, "models.dev:"), "/"); ok {
			r.Provider, r.ID, cp = p, id, p
		}
	}
	var pi Provider
	var mi Model
	if c != nil {
		pi = c.Providers[cp]
		mi = c.Models[cp+"/"+r.ID]
	}
	if r.BaseURL == "" {
		r.BaseURL = pi.API
		if r.BaseURL == "" {
			r.BaseURL = defaultBaseURL(cp)
		}
	}
	if r.Protocol == "" {
		r.Protocol = pi.Protocol
		if r.Protocol == "" {
			r.Protocol = protocolFromProvider(cp)
		}
	}
	if r.APIKeyEnv == "" && len(pi.Env) > 0 {
		r.APIKeyEnv = pi.Env[0]
	}
	if r.APIKeyEnv == "" {
		r.APIKeyEnv = defaultAPIKeyEnv(cp)
	}
	if r.Provider == "" {
		r.Provider = cp
	}
	if r.Limits.Context == 0 {
		r.Limits.Context = mi.LimitContext
	}
	if r.Limits.Output == 0 {
		r.Limits.Output = mi.LimitOutput
	}
	if r.Cost.Input == 0 && r.Cost.Output == 0 {
		r.Cost = Cost{mi.CostInput, mi.CostOutput}
	}
	for k, v := range spec.Headers {
		r.Headers[k] = v
	}
	if r.ID == "" {
		return nil, fmt.Errorf("model id is required")
	}
	if r.BaseURL == "" && r.Protocol == "" {
		return nil, fmt.Errorf("model %s/%s: base_url is required (not found in models.dev)", r.Provider, r.ID)
	}
	if r.Protocol == "" {
		r.Protocol = guessProtocol(r.Provider)
	}
	if r.BaseURL == "" {
		return nil, fmt.Errorf("model %s/%s: base_url is required (not found in models.dev)", r.Provider, r.ID)
	}
	if r.Protocol == "" {
		return nil, fmt.Errorf("model %s/%s: protocol is required", r.Provider, r.ID)
	}
	r.Name = mi.Name
	if r.Name == "" {
		r.Name = r.String()
	}
	return r, nil
}
func guessProtocol(p string) string {
	switch strings.ToLower(p) {
	case "anthropic", "claude":
		return "anthropic"
	case "google", "gemini":
		return "google"
	case "openai", "groq", "xai", "mistral", "openrouter", "deepseek", "zhipuai", "zai", "openai-compatible":
		return "openai"
	}
	return ""
}
func (r *Resolved) String() string {
	if r == nil {
		return ""
	}
	if r.Provider == "" {
		return r.ID
	}
	return r.Provider + "/" + r.ID
}
func (r *Resolved) CostUSD(in, out int) float64 {
	if r == nil {
		return 0
	}
	return (float64(in)*r.Cost.Input + float64(out)*r.Cost.Output) / 1_000_000
}
func (c *Catalog) Cost(model string, in, out int) float64 {
	if c == nil || model == "" {
		return 0
	}
	if m, ok := c.Models[model]; ok {
		return (float64(in)*m.CostInput + float64(out)*m.CostOutput) / 1_000_000
	}
	for _, m := range c.Models {
		if m.ID == model || m.CanonicalID == model {
			return (float64(in)*m.CostInput + float64(out)*m.CostOutput) / 1_000_000
		}
	}
	return 0
}
func (c *Catalog) Lookup(ref string) (Model, bool) {
	if c == nil {
		return Model{}, false
	}
	if m, ok := c.Models[ref]; ok {
		return m, true
	}
	for _, m := range c.Models {
		if m.ID == ref || m.CanonicalID == ref {
			return m, true
		}
	}
	return Model{}, false
}
func (c *Catalog) SortedModels() []Model {
	if c == nil {
		return nil
	}
	out := make([]Model, 0, len(c.Models))
	for _, m := range c.Models {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].ID < out[j].ID
	})
	return out
}
func (c *Catalog) SortedProviders() []Provider {
	if c == nil {
		return nil
	}
	out := make([]Provider, 0, len(c.Providers))
	for _, p := range c.Providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

var _ core.CostTable = (*Catalog)(nil)

func CachePath() (string, error) { return cachePath() }
func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "agore-eval", "models.dev.json"), nil
}
func readCache(path string) (*Catalog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := ParseCatalog(b)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(path); err == nil {
		c.FetchedAt = info.ModTime().UTC()
	}
	return c, nil
}
func writeCache(path string, c *Catalog) error {
	if len(c.raw) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return util.WriteFileAtomic(path, c.raw, 0o600)
}
