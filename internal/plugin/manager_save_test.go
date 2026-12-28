package plugin

import (
	"chatgo/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestSetEnabledSaveFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	ref := config.PluginRef{ID: "demo", Enabled: true}
	cfg := &config.Config{Plugins: []config.PluginRef{ref}}
	inst := &InstanceState{Ref: ref, status: StatusLoaded}
	m := &Manager{cfg: cfg, instances: map[string]*InstanceState{"demo": inst}}
	if err := m.SetEnabled("demo", false, nil, map[string]string{"key": "new"}); err == nil || !inst.Ref.Enabled || !cfg.Plugins[0].Enabled || inst.Ref.Settings != nil || inst.status != StatusLoaded {
		t.Fatal("save failure changed live configuration")
	}
}
