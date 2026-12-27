// Package modelcatalog fetches and caches model capability metadata from a
// models.dev-compatible JSON catalog. The cache lives at
// ~/.chatgo/model-catalog.json and feeds Config.LookupModelCapability.
package modelcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultURL is the public models.dev catalog.
const DefaultURL = "https://models.dev/api.json"

// Entry is one resolved model capability record.
type Entry struct {
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	ContextWindow int     `json:"context_window,omitempty"`
	InputPrice    float64 `json:"input_price_per_m,omitempty"`
	OutputPrice   float64 `json:"output_price_per_m,omitempty"`
	CachedPrice   float64 `json:"cached_input_price_per_m,omitempty"`
	Vision        *bool   `json:"vision,omitempty"`
	Reasoning     bool    `json:"reasoning,omitempty"`
}

// Cache is the on-disk catalog snapshot.
type Cache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Source    string    `json:"source"`
	Models    []Entry   `json:"models"`
}

// CachePath returns ~/.chatgo/model-catalog.json.
func CachePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".chatgo", "model-catalog.json"), nil
}

// Load reads the cached catalog, returning an empty slice when missing.
func Load() (Cache, error) {
	p, err := CachePath()
	if err != nil {
		return Cache{}, err
	}
	data, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return Cache{}, nil
	}
	if err != nil {
		return Cache{}, err
	}
	var c Cache
	if err := json.Unmarshal(data, &c); err != nil {
		return Cache{}, err
	}
	return c, nil
}

// Save writes the catalog cache atomically.
func Save(c Cache) error {
	p, err := CachePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".catalog-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, p)
}

// Fetch downloads a catalog and parses it. It understands models.dev's
// provider->models map shape and a flat {"models":[...]} list.
func Fetch(ctx context.Context, url string, hc *http.Client) (Cache, error) {
	if strings.TrimSpace(url) == "" {
		url = DefaultURL
	}
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Cache{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return Cache{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Cache{}, fmt.Errorf("下载模型目录失败 (%d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return Cache{}, err
	}
	models, err := Parse(data)
	if err != nil {
		return Cache{}, err
	}
	return Cache{FetchedAt: time.Now().UTC(), Source: url, Models: models}, nil
}

// Parse extracts capability entries from catalog JSON.
func Parse(data []byte) ([]Entry, error) {
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("解析模型目录失败: %w", err)
	}
	var out []Entry
	if arr, ok := root["models"].([]any); ok {
		for _, it := range arr {
			if m, ok := it.(map[string]any); ok {
				e := parseModelEntry("", m)
				if e.Model != "" {
					out = append(out, e)
				}
			}
		}
		return out, nil
	}
	// models.dev shape: { "<provider>": { "models": { "<modelId>": {...} } } }
	for provider, pv := range root {
		pm, ok := pv.(map[string]any)
		if !ok {
			continue
		}
		models, ok := pm["models"].(map[string]any)
		if !ok {
			continue
		}
		for id, mv := range models {
			mm, ok := mv.(map[string]any)
			if !ok {
				continue
			}
			if _, has := mm["id"]; !has {
				mm["id"] = id
			}
			e := parseModelEntry(provider, mm)
			if e.Model != "" {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

func parseModelEntry(provider string, m map[string]any) Entry {
	e := Entry{Provider: provider}
	if p, ok := m["provider"].(string); ok && p != "" {
		e.Provider = p
	}
	if id, ok := m["id"].(string); ok {
		e.Model = id
	}
	if limit, ok := m["limit"].(map[string]any); ok {
		if c, ok := num(limit["context"]); ok {
			e.ContextWindow = int(c)
		}
	}
	if cost, ok := m["cost"].(map[string]any); ok {
		if v, ok := num(cost["input"]); ok {
			e.InputPrice = v
		}
		if v, ok := num(cost["output"]); ok {
			e.OutputPrice = v
		}
		if v, ok := num(cost["cache_read"]); ok {
			e.CachedPrice = v
		} else if v, ok := num(cost["cache_read_input"]); ok {
			e.CachedPrice = v
		}
	}
	if v, ok := m["reasoning"].(bool); ok {
		e.Reasoning = v
	}
	if mod, ok := m["modalities"].(map[string]any); ok {
		if inputs, ok := mod["input"].([]any); ok {
			vision := false
			for _, in := range inputs {
				if s, ok := in.(string); ok && (s == "image" || s == "pdf") {
					vision = true
				}
			}
			e.Vision = &vision
		}
	}
	if att, ok := m["attachment"].(bool); ok && e.Vision == nil {
		v := att
		e.Vision = &v
	}
	return e
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
