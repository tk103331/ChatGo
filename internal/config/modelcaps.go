package config

import (
	"strings"
	"sync"

	"chatgo/internal/modelcatalog"
)

var (
	catalogMu      sync.RWMutex
	catalogEntries []modelcatalog.Entry
	// CatalogLoaded reports whether a models.dev cache was loaded.
	CatalogLoaded bool
)

// SetModelCatalog replaces the in-memory model catalog entries.
func SetModelCatalog(entries []modelcatalog.Entry) {
	catalogMu.Lock()
	catalogEntries = entries
	CatalogLoaded = len(entries) > 0
	catalogMu.Unlock()
}

// ReloadModelCatalog loads ~/.chatgo/model-catalog.json into memory.
func ReloadModelCatalog() {
	c, err := modelcatalog.Load()
	if err == nil {
		SetModelCatalog(c.Models)
	}
}

// ModelCapabilityInfo is the resolved capability and price of a model.
type ModelCapabilityInfo struct {
	ContextWindow        int
	InputPricePerM       float64
	OutputPricePerM      float64
	CachedInputPricePerM float64
	Vision               *bool
}

// SupportsVision reports whether the model can accept images. Unknown models
// default to true so screenshots still work unless explicitly disabled.
func (info ModelCapabilityInfo) SupportsVision() bool {
	return info.Vision == nil || *info.Vision
}

func boolPtr(v bool) *bool { return &v }

// builtinModelCaps matches model names by lowercase substring. Values are
// approximate list prices in USD per million tokens and common context
// windows; users can override any of them in config.model_caps.
var builtinModelCaps = []struct {
	match string
	info  ModelCapabilityInfo
}{
	{"gpt-4o-mini", ModelCapabilityInfo{128000, 0.15, 0.60, 0.075, boolPtr(true)}},
	{"gpt-4.1-mini", ModelCapabilityInfo{1000000, 0.40, 1.60, 0.10, boolPtr(true)}},
	{"gpt-4.1-nano", ModelCapabilityInfo{1000000, 0.10, 0.40, 0.025, boolPtr(true)}},
	{"gpt-4.1", ModelCapabilityInfo{1000000, 2.00, 8.00, 0.50, boolPtr(true)}},
	{"gpt-4o", ModelCapabilityInfo{128000, 2.50, 10.00, 1.25, boolPtr(true)}},
	{"o3-mini", ModelCapabilityInfo{200000, 1.10, 4.40, 0.55, nil}},
	{"o1", ModelCapabilityInfo{200000, 15.00, 60.00, 7.50, nil}},
	{"claude-opus-4", ModelCapabilityInfo{200000, 15.00, 75.00, 1.50, boolPtr(true)}},
	{"claude-sonnet-4", ModelCapabilityInfo{200000, 3.00, 15.00, 0.30, boolPtr(true)}},
	{"claude-3-7-sonnet", ModelCapabilityInfo{200000, 3.00, 15.00, 0.30, boolPtr(true)}},
	{"claude-3-5-sonnet", ModelCapabilityInfo{200000, 3.00, 15.00, 0.30, boolPtr(true)}},
	{"claude-3-5-haiku", ModelCapabilityInfo{200000, 0.80, 4.00, 0.08, nil}},
	{"claude-haiku-4", ModelCapabilityInfo{200000, 1.00, 5.00, 0.10, nil}},
	{"deepseek-chat", ModelCapabilityInfo{64000, 0.27, 1.10, 0.07, boolPtr(false)}},
	{"deepseek-reasoner", ModelCapabilityInfo{64000, 0.55, 2.19, 0.14, boolPtr(false)}},
	{"gemini-2.5-pro", ModelCapabilityInfo{1000000, 1.25, 10.00, 0.31, boolPtr(true)}},
	{"gemini-2.5-flash", ModelCapabilityInfo{1000000, 0.30, 2.50, 0.075, boolPtr(true)}},
	{"gemini-2.0-flash", ModelCapabilityInfo{1000000, 0.10, 0.40, 0.025, boolPtr(true)}},
	{"qwen-max", ModelCapabilityInfo{32000, 1.60, 6.40, 0.40, nil}},
	{"qwen-plus", ModelCapabilityInfo{128000, 0.40, 1.20, 0.10, nil}},
	{"llama", ModelCapabilityInfo{128000, 0, 0, 0, nil}},
}

// LookupModelCapability resolves a model's capabilities: user overrides in
// config.model_caps first (provider::model or model match), then the built-in
// table. Unknown models return a zero struct (callers use fallback defaults).
func (c *Config) LookupModelCapability(provider, model string) ModelCapabilityInfo {
	if c != nil {
		full := provider + "::" + model
		for _, mc := range c.ModelCaps {
			if mc.Model == "" {
				continue
			}
			if mc.Model == full || mc.Model == model {
				var info ModelCapabilityInfo
				// Start from built-in values so a partial override keeps
				// the rest.
				for _, b := range builtinModelCaps {
					if strings.Contains(strings.ToLower(model), b.match) {
						info = b.info
						break
					}
				}
				if mc.ContextWindow > 0 {
					info.ContextWindow = mc.ContextWindow
				}
				if mc.InputPricePerM > 0 {
					info.InputPricePerM = mc.InputPricePerM
				}
				if mc.OutputPricePerM > 0 {
					info.OutputPricePerM = mc.OutputPricePerM
				}
				if mc.CachedInputPricePerM > 0 {
					info.CachedInputPricePerM = mc.CachedInputPricePerM
				}
				if mc.Vision != nil {
					info.Vision = mc.Vision
				}
				return info
			}
		}
	}
	catalogMu.RLock()
	for _, e := range catalogEntries {
		if !modelMatches(e.Model, model) {
			continue
		}
		if e.Provider != "" && provider != "" && !strings.EqualFold(e.Provider, provider) && !strings.HasSuffix(strings.ToLower(e.Model), "/"+strings.ToLower(model)) {
			continue
		}
		info := ModelCapabilityInfo{
			ContextWindow: e.ContextWindow, InputPricePerM: e.InputPrice,
			OutputPricePerM: e.OutputPrice, CachedInputPricePerM: e.CachedPrice,
			Vision: e.Vision,
		}
		if info.ContextWindow == 0 {
			info.ContextWindow = 0
		}
		catalogMu.RUnlock()
		return info
	}
	catalogMu.RUnlock()
	low := strings.ToLower(model)
	for _, b := range builtinModelCaps {
		if strings.Contains(low, b.match) {
			return b.info
		}
	}
	return ModelCapabilityInfo{}
}

// Cost estimates the USD cost of a call given token usage. Cached input
// tokens are priced at the cached rate when configured.
func (info ModelCapabilityInfo) Cost(input, cached, output int) float64 {
	uncached := input - cached
	if uncached < 0 {
		uncached = 0
	}
	cost := float64(uncached)/1e6*info.InputPricePerM + float64(output)/1e6*info.OutputPricePerM
	if cached > 0 {
		rate := info.CachedInputPricePerM
		if rate <= 0 {
			rate = info.InputPricePerM
		}
		cost += float64(cached) / 1e6 * rate
	}
	return cost
}

func modelMatches(entryModel, model string) bool {
	if entryModel == "" || model == "" {
		return false
	}
	if strings.EqualFold(entryModel, model) {
		return true
	}
	lowEntry, lowModel := strings.ToLower(entryModel), strings.ToLower(model)
	if strings.HasSuffix(lowEntry, "/"+lowModel) {
		return true
	}
	return false
}
