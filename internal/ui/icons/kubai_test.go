package icons

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestKubaiCoreMappingsAndRender(t *testing.T) {
	prev := KubaiEnabled()
	t.Cleanup(func() { SetKubaiEnabled(prev) })

	required := []string{
		// Primary navigation rail
		"message-square", "messages-square", "users", "clock",
		"columns-2", "kanban", "bot", "brain", "book-open", "layout-grid",
		"chart-column", "settings", "sun", "moon", "palette",
		// All 17 settings tabs
		"appearance", "quick", "models", "context", "memory",
		"prompts", "voice", "tools", "computeruse", "agents",
		"channels", "plugins", "browser", "remote", "system",
		"experimental", "data",
		// Workspace, center tabs, toolbars, buttons, stats, board, feedback, home
		"history", "folder", "folder-git-2", "file-text", "file", "globe", "code", "terminal",
		"git-branch", "git-fork", "image", "pencil", "eye", "eye-off", "play", "copy",
		"lock", "lock-open", "save", "circle-alert", "wifi-off", "trash",
		"calendar", "activity", "trending-up", "banknote", "wand", "shield",
		"hard-drive", "download", "share", "server", "inbox",
		"circle-check", "triangle-alert", "circle-x", "info",
		"arrow-down", "arrow-up", "chevron-down", "chevron-left", "chevron-right",
		"circle", "external-link", "key-round", "layout-panel-left", "panel-left",
		"maximize", "move", "refresh-cw", "reply", "rows-2", "square", "send",
	}
	for _, name := range required {
		if ic := Kubai(name); ic == nil {
			t.Errorf("Kubai(%q) returned nil", name)
		}
		if _, ok := Get(lucideFallbackName(name)); !ok {
			t.Errorf("lucideFallbackName(%q) = %q not found in embedded SVGs", name, lucideFallbackName(name))
		}
	}

	if got := NameOf(Must("refresh-cw")); got != "refresh-cw" {
		t.Fatalf("NameOf(Must(\"refresh-cw\")) = %q, want \"refresh-cw\"", got)
	}

	seen := map[string]bool{}
	for _, p := range AgentKubaiPresets {
		if seen[p.ID] {
			t.Errorf("duplicate AgentKubaiPreset ID %q", p.ID)
		}
		seen[p.ID] = true
		if Kubai(p.ID) == nil {
			t.Errorf("AgentKubaiPreset %q has nil Kubai icon", p.ID)
		}
		if _, ok := Get(lucideFallbackName(p.ID)); !ok {
			t.Errorf("AgentKubaiPreset %q fallback %q missing from embedded SVGs", p.ID, lucideFallbackName(p.ID))
		}
		ref := KubaiRef(p.ID)
		gotName, ok := ParseKubaiRef(ref)
		if !ok || gotName != p.ID {
			t.Errorf("ParseKubaiRef(%q) = (%q, %v), want (%q, true)", ref, gotName, ok, p.ID)
		}
		if AgentKubaiLabel(ref) != p.Label {
			t.Errorf("AgentKubaiLabel(%q) = %q, want %q", ref, AgentKubaiLabel(ref), p.Label)
		}
	}
	if _, ok := ParseKubaiRef("/tmp/icon.png"); ok {
		t.Error("ParseKubaiRef accepted file path")
	}
	if _, ok := ParseKubaiRef("kubai:does-not-exist"); ok {
		t.Error("ParseKubaiRef accepted unknown Kubai name")
	}

	for _, enabled := range []bool{true, false} {
		SetKubaiEnabled(enabled)
		if KubaiEnabled() != enabled {
			t.Fatalf("KubaiEnabled() = %v, want %v", KubaiEnabled(), enabled)
		}
		tr := mgo.NewTester(func(c *mgo.Context) {
			k := c.Theme()
			mgo.Row(c).Gap(4).Children(func() {
				DrawKubai(c, "chat", 20, k.Accent, true, false)
				DrawKubai(c, "settings", 18, k.TextMuted, false, true)
				DrawKubaiBadge(c, "sparkles", 36, 20, k.Accent, true, true)
				DrawKubai(c, "appearance", 17, k.Accent, true, false)
				DrawSVG(c, Must("refresh-cw"), 16, k.Text, false, true)
				DrawSVG(c, Must("plus"), 16, k.Text, false, false)
				if !DrawKubaiAgentIcon(c, KubaiRef("rocket"), 56, k.Accent, false) {
					t.Error("DrawKubaiAgentIcon(56) returned false")
				}
				if !DrawKubaiAgentIcon(c, KubaiRef("cat"), 20, k.Accent, true) {
					t.Error("DrawKubaiAgentIcon(20) returned false")
				}
			})
		}, 360, 96)
		tr.Frame()
	}
}
