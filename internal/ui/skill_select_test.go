package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"chatgo/pkg/models"
)

func TestSkillPromptAutoSelectsRelevantBody(t *testing.T) {
	cw := testWindow()
	cw.skills.loaded = true
	cw.skills.list = []skill{
		{ID: "code-review", Name: "Code Review", Description: "审查代码变更和潜在缺陷", Body: "REVIEW-BODY"},
		{ID: "weather", Name: "Weather", Description: "查询天气和穿衣建议", Body: "WEATHER-BODY"},
		{ID: "pdf", Name: "PDF", Description: "extract pdf tables", Body: "PDF-BODY"},
		{ID: "deploy", Name: "Deploy", Description: "发布和回滚服务", Body: "DEPLOY-BODY"},
	}
	cw.cfg.SkillsEnabled = []string{"code-review", "weather", "pdf", "deploy"}
	conv := &models.Conversation{ID: "c1", Agent: ""}
	conv.Messages = append(conv.Messages, conv.NewHumanMessage("u1", "帮我审查这段代码的缺陷", time.Now()))

	got := cw.skillPromptFor(conv, lastHumanText(conv))
	if !strings.Contains(got, "可用 Skills") || !strings.Contains(got, "Code Review") {
		t.Fatalf("catalog missing: %s", got)
	}
	if !strings.Contains(got, "REVIEW-BODY") {
		t.Fatalf("relevant skill body not loaded: %s", got)
	}
	if strings.Contains(got, "WEATHER-BODY") || strings.Contains(got, "PDF-BODY") || strings.Contains(got, "DEPLOY-BODY") {
		t.Fatalf("unrelated skill bodies should stay out: %s", got)
	}

	// Pinning a skill loads its body regardless of the query.
	cw.skillPinned = map[string]bool{"wechat": true, "weather": true}
	got = cw.skillPromptFor(conv, "hello")
	if !strings.Contains(got, "WEATHER-BODY") {
		t.Fatalf("pinned skill body missing: %s", got)
	}

	// Disabling auto selection restores injecting all enabled bodies.
	off := false
	cw.cfg.SkillAutoSelect = &off
	got = cw.skillPromptFor(conv, "hello")
	for _, want := range []string{"REVIEW-BODY", "WEATHER-BODY", "PDF-BODY", "DEPLOY-BODY"} {
		if !strings.Contains(got, want) {
			t.Fatalf("legacy mode missing %s: %s", want, got)
		}
	}
}

func TestSkillToolLoadsBodyByName(t *testing.T) {
	cw := testWindow()
	cw.skills.loaded = true
	cw.skills.list = []skill{
		{ID: "s1", Name: "Code Review", Description: "review", Body: "BODY-1"},
	}
	cw.cfg.SkillsEnabled = []string{"s1"}
	def, ok := cw.skillToolDefinition()
	if !ok || def.Name != "skill" {
		t.Fatalf("skill tool missing: %+v", def)
	}
	out, err := def.Handler(context.Background(), `{"name":"code review"}`)
	if err != nil || out != "BODY-1" {
		t.Fatalf("skill tool result = %q, %v", out, err)
	}
	if _, err := def.Handler(context.Background(), `{"name":"nope"}`); err == nil {
		t.Fatal("unknown skill should fail")
	}
}
