package config

import (
	"testing"

	"chatgo/internal/modelcatalog"
)

func TestLookupModelCapabilityAndCost(t *testing.T) {
	cfg := &Config{}
	info := cfg.LookupModelCapability("openai", "gpt-4o-mini")
	if info.ContextWindow != 128000 || info.InputPricePerM == 0 {
		t.Fatalf("builtin lookup failed: %+v", info)
	}
	// 1M input, 0.25M cached, 0.5M output.
	cost := info.Cost(1_000_000, 250_000, 500_000)
	want := 0.75*0.15 + 0.25*0.075 + 0.5*0.60
	if cost < want-1e-9 || cost > want+1e-9 {
		t.Fatalf("cost = %v want %v", cost, want)
	}
	// User override keeps built-in fields not overridden.
	cfg.ModelCaps = []ModelCapability{{Model: "openai::gpt-4o-mini", ContextWindow: 64, InputPricePerM: 1}}
	info = cfg.LookupModelCapability("openai", "gpt-4o-mini")
	if info.ContextWindow != 64 || info.InputPricePerM != 1 || info.OutputPricePerM == 0 {
		t.Fatalf("override wrong: %+v", info)
	}
	if got := cfg.LookupModelCapability("x", "unknown-model"); got.ContextWindow != 0 {
		t.Fatalf("unknown model should be zero: %+v", got)
	}
}

func TestVisionCapabilityOverride(t *testing.T) {
	cfg := &Config{}
	if !cfg.LookupModelCapability("p", "gpt-4o").SupportsVision() {
		t.Fatal("gpt-4o should support vision")
	}
	if cfg.LookupModelCapability("p", "deepseek-chat").SupportsVision() {
		t.Fatal("deepseek-chat should be text-only")
	}
	if !cfg.LookupModelCapability("p", "unknown-model").SupportsVision() {
		t.Fatal("unknown model defaults to vision-capable")
	}
	f := false
	cfg.ModelCaps = []ModelCapability{{Model: "p::gpt-4o", Vision: &f}}
	if cfg.LookupModelCapability("p", "gpt-4o").SupportsVision() {
		t.Fatal("override false ignored")
	}
}

func TestModelCatalogOverridesBuiltin(t *testing.T) {
	defer SetModelCatalog(nil)
	v := true
	SetModelCatalog([]modelcatalog.Entry{{Provider: "openai", Model: "gpt-4o-mini", ContextWindow: 32000, InputPrice: 9, Vision: &v}})
	cfg := &Config{}
	info := cfg.LookupModelCapability("openai", "gpt-4o-mini")
	if info.ContextWindow != 32000 || info.InputPricePerM != 9 {
		t.Fatalf("catalog not used: %+v", info)
	}
	// User override still wins over catalog.
	cfg.ModelCaps = []ModelCapability{{Model: "openai::gpt-4o-mini", ContextWindow: 16000}}
	if got := cfg.LookupModelCapability("openai", "gpt-4o-mini"); got.ContextWindow != 16000 {
		t.Fatalf("override should win: %+v", got)
	}
}
