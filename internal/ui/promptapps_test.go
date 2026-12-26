package ui

import (
	"strings"
	"testing"

	"chatgo/internal/config"
)

func TestPromptSlashCommandsAndLookup(t *testing.T) {
	cw := testWindow()
	cw.cfg.Prompts = []config.PromptTemplate{{Name: "Code Explain", Content: "解释这段代码"}}
	cw.cfg.PromptApps = []config.PromptApp{{
		Name: "Translate", Description: "翻译", Template: "把 {{text}} 翻译成 {{lang}}",
		Fields: []config.PromptAppField{{Name: "text", Required: true}, {Name: "lang", Default: "英文"}},
	}}
	pcmds := cw.promptSlashCommands()
	if len(pcmds) != 1 || pcmds[0].Name != "prompt-code-explain" {
		t.Fatalf("prompt commands = %+v", pcmds)
	}
	if p, ok := findPromptBySlash(cw.cfg, "prompt-code-explain"); !ok || p.Content != "解释这段代码" {
		t.Fatalf("prompt lookup failed: %+v %v", p, ok)
	}
	acmds := cw.promptAppSlashCommands()
	if len(acmds) != 1 || !strings.HasPrefix(acmds[0].Name, "app-translate") {
		t.Fatalf("app commands = %+v", acmds)
	}
	if idx, app, ok := findPromptAppBySlash(cw.cfg, acmds[0].Name); !ok || idx != 0 || app.Name != "Translate" {
		t.Fatalf("app lookup failed: %d %+v %v", idx, app, ok)
	}
}
