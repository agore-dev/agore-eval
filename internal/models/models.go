package models

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

const (
	modelsDevURL = "https://models.dev/api.json"
	cacheTTL     = 24 * time.Hour
)

type Provider struct {
	ID       string
	Name     string
	API      string
	Env      []string
	NPM      string
	Protocol string
}

type Model struct {
	Provider     string
	ID           string
	Name         string
	CanonicalID  string
	LimitContext int
	LimitOutput  int
	CostInput    float64
	CostOutput   float64
	ToolCall     bool
	Structured   bool
	Reasoning    bool
}

type Catalog struct {
	Providers map[string]Provider
	Models    map[string]Model
	FetchedAt time.Time
}

// stringList accepts both a string and an array of strings.
type stringList []string

func (s *stringList) UnmarshalJSON(b []byte) error {
	var single string
	if err := json.Unmarshal(b, &single); err == nil {
		*s = []string{single}
		return nil
	}
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*s = list
	return nil
}

type providerJSON struct {
	ID     string               `json:"id"`
	Name   string               `json:"name"`
	API    string               `json:"api"`
	Env    stringList           `json:"env"`
	NPM    string               `json:"npm"`
	Models map[string]modelJSON `json:"models"`
}

type modelJSON struct {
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

var (
	mu     sync.Mutex
	loadMu sync.Mutex
	cache  *Catalog
)

// Load returns a models.dev catalog from the in-memory or disk cache, fetching
// it when the cache is stale. A stale disk cache is used if the network fails.
func Load(ctx context.Context) (*Catalog, error) {
	mu.Lock()
	c := cache
	mu.Unlock()
	if c != nil && time.Since(c.FetchedAt) < cacheTTL {
		return c, nil
	}
	path, _ := cachePath()
	if path != "" {
		if disk, err := readCache(path); err == nil && time.Since(disk.FetchedAt) < cacheTTL {
			mu.Lock()
			cache = disk
			mu.Unlock()
			return disk, nil
		}
	}
	loadMu.Lock()
	defer loadMu.Unlock()
	mu.Lock()
	c = cache
	mu.Unlock()
	if c != nil && time.Since(c.FetchedAt) < cacheTTL {
		return c, nil
	}
	fetched, err := Fetch(ctx)
	if err != nil {
		if path != "" {
			if disk, cacheErr := readCache(path); cacheErr == nil {
				mu.Lock()
				cache = disk
				mu.Unlock()
				return disk, nil
			}
		}
		return nil, err
	}
	if path != "" {
		_ = writeCache(path, fetched)
	}
	mu.Lock()
	cache = fetched
	mu.Unlock()
	return fetched, nil
}

// Refresh fetches the catalog and updates the in-memory and disk caches.
func Refresh(ctx context.Context) (*Catalog, error) {
	c, err := Fetch(ctx)
	if err != nil {
		return nil, err
	}
	if path, err := cachePath(); err == nil && path != "" {
		_ = writeCache(path, c)
	}
	mu.Lock()
	cache = c
	mu.Unlock()
	return c, nil
}

// LoadCached reads the catalog from disk without touching the network. The
// boolean reports whether the cached copy is stale.
func LoadCached() (*Catalog, bool, error) {
	path, err := cachePath()
	if err != nil {
		return nil, false, err
	}
	c, err := readCache(path)
	if err != nil {
		return nil, false, err
	}
	mu.Lock()
	cache = c
	mu.Unlock()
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
	var raw map[string]providerJSON
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode models.dev: %w", err)
	}
	return buildCatalog(raw), nil
}

func buildCatalog(raw map[string]providerJSON) *Catalog {
	c := &Catalog{
		Providers: map[string]Provider{},
		Models:    map[string]Model{},
		FetchedAt: time.Now().UTC(),
	}
	for pid, p := range raw {
		id := p.ID
		if id == "" {
			id = pid
		}
		protocol := protocolFromNPM(p.NPM)
		if protocol == "" {
			protocol = protocolFromProvider(id)
		}
		api := p.API
		if api == "" {
			api = defaultBaseURL(id)
		}
		c.Providers[id] = Provider{
			ID:       id,
			Name:     p.Name,
			API:      api,
			Env:      append([]string(nil), p.Env...),
			NPM:      p.NPM,
			Protocol: protocol,
		}
		for mid, m := range p.Models {
			modelID := m.ID
			if modelID == "" {
				modelID = mid
			}
			c.Models[id+"/"+modelID] = Model{
				Provider:     id,
				ID:           modelID,
				Name:         m.Name,
				CanonicalID:  m.CanonicalModelID,
				LimitContext: m.Limit.Context,
				LimitOutput:  m.Limit.Output,
				CostInput:    m.Cost.Input,
				CostOutput:   m.Cost.Output,
				ToolCall:     m.ToolCall,
				Structured:   m.StructuredOutput,
				Reasoning:    m.Reasoning,
			}
		}
	}
	return c
}

func protocolFromNPM(npm string) string {
	switch {
	case strings.Contains(npm, "anthropic"):
		return "anthropic"
	case strings.Contains(npm, "google"):
		return "google"
	case strings.Contains(npm, "openai-compatible"):
		return "openai"
	case strings.Contains(npm, "openai"):
		return "openai"
	case strings.Contains(npm, "openrouter"):
		return "openai"
	case strings.Contains(npm, "groq"):
		return "openai"
	case strings.Contains(npm, "xai"):
		return "openai"
	case strings.Contains(npm, "mistral"):
		return "openai"
	default:
		return ""
	}
}

func protocolFromProvider(id string) string {
	switch id {
	case "openai", "groq", "xai", "mistral", "openrouter", "deepseek":
		return "openai"
	case "anthropic":
		return "anthropic"
	case "google":
		return "google"
	default:
		return ""
	}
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
	default:
		return ""
	}
}

// Spec is the minimal model definition used for resolution.
type Spec struct {
	Ref       string
	Provider  string
	ID        string
	BaseURL   string
	Protocol  string
	APIKeyEnv string
	Headers   map[string]string
	Params    Params
	Limits    Limits
	Cost      Cost
}

type Params struct {
	Temperature *float64
	MaxTokens   int
}

type Limits struct {
	Context int
	Output  int
}

type Cost struct {
	Input  float64
	Output float64
}

type ProviderSpec struct {
	Ref       string
	Protocol  string
	BaseURL   string
	APIKeyEnv string
	Headers   map[string]string
}

type Resolved struct {
	Provider  string
	ID        string
	Ref       string
	Name      string
	BaseURL   string
	Protocol  string
	APIKeyEnv string
	Headers   map[string]string
	Params    Params
	Limits    Limits
	Cost      Cost
}

// Resolve merges explicit Model fields, the Provider definition, and the
// models.dev catalog. Explicit fields win, then the provider definition, then
// models.dev.
func (c *Catalog) Resolve(spec Spec, provider *ProviderSpec) (*Resolved, error) {
	r := &Resolved{
		Provider:  spec.Provider,
		ID:        spec.ID,
		BaseURL:   spec.BaseURL,
		Protocol:  spec.Protocol,
		APIKeyEnv: spec.APIKeyEnv,
		Headers:   map[string]string{},
		Params:    spec.Params,
		Limits:    spec.Limits,
		Cost:      spec.Cost,
	}
	catalogProvider := spec.Provider
	if strings.HasPrefix(spec.Ref, "models.dev:") {
		rest := strings.TrimPrefix(spec.Ref, "models.dev:")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid models.dev ref %q (want provider/model)", spec.Ref)
		}
		r.Provider, r.ID = parts[0], parts[1]
		catalogProvider = parts[0]
	}
	var providerInfo Provider
	if provider != nil && strings.HasPrefix(provider.Ref, "models.dev:") {
		catalogProvider = strings.TrimPrefix(provider.Ref, "models.dev:")
		if r.Provider == "" {
			r.Provider = catalogProvider
		}
	}
	var modelInfo Model
	if c != nil {
		providerInfo = c.Providers[catalogProvider]
		modelInfo = c.Models[catalogProvider+"/"+r.ID]
	}
	if provider != nil {
		if provider.Protocol != "" {
			providerInfo.Protocol = provider.Protocol
		}
		if provider.BaseURL != "" {
			providerInfo.API = provider.BaseURL
		}
		if provider.APIKeyEnv != "" {
			providerInfo.Env = []string{provider.APIKeyEnv}
		}
		for k, v := range provider.Headers {
			r.Headers[k] = v
		}
	}
	if r.BaseURL == "" {
		r.BaseURL = providerInfo.API
	}
	if r.Protocol == "" {
		r.Protocol = providerInfo.Protocol
	}
	if r.APIKeyEnv == "" && len(providerInfo.Env) > 0 {
		r.APIKeyEnv = providerInfo.Env[0]
	}
	if r.Provider == "" {
		r.Provider = catalogProvider
	}
	if r.Limits.Context == 0 {
		r.Limits.Context = modelInfo.LimitContext
	}
	if r.Limits.Output == 0 {
		r.Limits.Output = modelInfo.LimitOutput
	}
	if r.Cost.Input == 0 && r.Cost.Output == 0 {
		r.Cost = Cost{Input: modelInfo.CostInput, Output: modelInfo.CostOutput}
	}
	if spec.Ref == "" {
		_ = r // reference is derived from provider and id
	}
	for k, v := range spec.Headers {
		r.Headers[k] = v
	}
	if r.ID == "" {
		return nil, fmt.Errorf("model id is required")
	}
	if r.Provider == "" && (r.BaseURL == "" || r.Protocol == "") {
		return nil, fmt.Errorf("model provider is required (or set protocol and base_url inline)")
	}
	if r.BaseURL == "" {
		return nil, fmt.Errorf("model %s/%s: base_url is required (not found in models.dev or Provider definition)", r.Provider, r.ID)
	}
	if r.Protocol == "" {
		return nil, fmt.Errorf("model %s/%s: protocol is required (cannot infer from models.dev or Provider definition)", r.Provider, r.ID)
	}
	if r.Name == "" {
		r.Name = modelInfo.Name
		if r.Name == "" {
			r.Name = r.String()
		}
	}
	return r, nil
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

func (r *Resolved) CostUSD(inputTokens, outputTokens int) float64 {
	if r == nil {
		return 0
	}
	return (float64(inputTokens)*r.Cost.Input + float64(outputTokens)*r.Cost.Output) / 1_000_000
}

func (c *Catalog) Cost(model string, inputTokens, outputTokens int) float64 {
	if c == nil || model == "" {
		return 0
	}
	if m, ok := c.Models[model]; ok {
		return (float64(inputTokens)*m.CostInput + float64(outputTokens)*m.CostOutput) / 1_000_000
	}
	for _, m := range c.Models {
		if m.ID == model || m.CanonicalID == model {
			return (float64(inputTokens)*m.CostInput + float64(outputTokens)*m.CostOutput) / 1_000_000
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

// SortedModels returns all models ordered by provider and model id.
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

// SortedProviders returns all providers ordered by id.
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

// CachePath is the models.dev disk cache location.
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
	var raw map[string]providerJSON
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	c := buildCatalog(raw)
	info, err := os.Stat(path)
	if err == nil {
		c.FetchedAt = info.ModTime().UTC()
	}
	return c, nil
}

func writeCache(path string, c *Catalog) error {
	raw := map[string]providerJSON{}
	for pid, p := range c.Providers {
		raw[pid] = providerJSON{ID: p.ID, Name: p.Name, API: p.API, Env: p.Env, NPM: p.NPM}
	}
	for key, m := range c.Models {
		pid, mid, ok := strings.Cut(key, "/")
		if !ok {
			continue
		}
		p := raw[pid]
		if p.Models == nil {
			p.Models = map[string]modelJSON{}
		}
		p.Models[mid] = modelJSON{
			ID:               m.ID,
			Name:             m.Name,
			CanonicalModelID: m.CanonicalID,
			Limit: struct {
				Context int `json:"context"`
				Output  int `json:"output"`
			}{m.LimitContext, m.LimitOutput},
			Cost: struct {
				Input  float64 `json:"input"`
				Output float64 `json:"output"`
			}{m.CostInput, m.CostOutput},
			ToolCall:         m.ToolCall,
			StructuredOutput: m.Structured,
			Reasoning:        m.Reasoning,
		}
		raw[pid] = p
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
