package llm

import (
	"strings"
	"testing"
)

func TestEnsureActiveWorkReplacesAndPrepends(t *testing.T) {
	aw := "当前任务：修复登录\n未完成：\n- 补测试"
	s := "## Active work\n旧的\n\n## Constraints\n无"
	got := EnsureActiveWork(s, aw)
	if !strings.Contains(got, "修复登录") || strings.Contains(got, "旧的") || !strings.Contains(got, "## Constraints") {
		t.Fatalf("active work not replaced: %s", got)
	}
	got = EnsureActiveWork("## Constraints\n无", aw)
	if !strings.HasPrefix(got, "## Active work") || !strings.Contains(got, "## Constraints") {
		t.Fatalf("active work not prepended: %s", got)
	}
	if EnsureActiveWork(s, "") != s {
		t.Fatal("empty active work should not change summary")
	}
}

func TestExtractAndEnsureIdentifiers(t *testing.T) {
	msgs := []ChatMessage{
		{Role: "user", Content: "修复 internal/ui/context.go 并部署到 https://example.com/app，分支 feature/login，提交 a1b2c3d，版本 v1.2.3，issue AB-42"},
	}
	ids := ExtractIdentifiers(msgs)
	joined := strings.Join(ids, "\n")
	for _, want := range []string{"internal/ui/context.go", "https://example.com/app", "feature/login", "a1b2c3d", "v1.2.3", "AB-42"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing identifier %q in %v", want, ids)
		}
	}
	summary := "## Active work\n继续\n\n## Context\n修改了 context.go"
	fixed := EnsureIdentifiers(summary, ids)
	if !strings.Contains(fixed, "## 关键标识符") || !strings.Contains(fixed, "feature/login") {
		t.Fatalf("identifiers not appended: %s", fixed)
	}
	// Identifiers already present should not add a second section.
	full := summary + " 分支 feature/login 提交 a1b2c3d 版本 v1.2.3 https://example.com/app internal/ui/context.go AB-42"
	if got := EnsureIdentifiers(full, ids); strings.Contains(got, "关键标识符") {
		t.Fatalf("unexpected duplicate identifier section: %s", got)
	}
}

func TestEnsureSummarySections(t *testing.T) {
	got := EnsureSummarySections("## Active work\n做任务")
	for _, h := range []string{"## Active work", "## Constraints", "## Decisions", "## Context"} {
		if !strings.Contains(got, h) {
			t.Fatalf("missing %s in %s", h, got)
		}
	}
	full := "## Active work\na\n## Constraints\nb\n## Decisions\nc\n## Context\nd"
	if EnsureSummarySections(full) != full {
		t.Fatal("complete summary should be unchanged")
	}
}
