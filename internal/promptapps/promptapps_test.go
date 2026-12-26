package promptapps

import (
	"strings"
	"testing"
)

func TestPlaceholdersAndRender(t *testing.T) {
	tpl := "把 {{text}} 翻译成 {{ language }}，语气：{{tone}}。{{text}}"
	got := Placeholders(tpl)
	if len(got) != 3 || got[0] != "text" || got[1] != "language" || got[2] != "tone" {
		t.Fatalf("placeholders = %v", got)
	}
	out := Render(tpl, map[string]string{"text": "你好", "language": "英文"})
	if !strings.Contains(out, "你好") || !strings.Contains(out, "英文") || !strings.Contains(out, "语气：。") {
		t.Fatalf("render = %q", out)
	}
}

func TestValidateRequired(t *testing.T) {
	fields := []Field{{Name: "text", Required: true}, {Name: "lang", Required: true, Default: "en"}}
	missing := Validate("{{text}} {{lang}}", fields, map[string]string{})
	if len(missing) != 1 || missing[0] != "text" {
		t.Fatalf("missing = %v", missing)
	}
	missing = Validate("{{text}} {{lang}}", fields, map[string]string{"text": "hi"})
	if len(missing) != 0 {
		t.Fatalf("missing = %v", missing)
	}
}
