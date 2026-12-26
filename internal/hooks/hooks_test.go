package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeHooks(t *testing.T, body string) *Manager {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return New(path)
}

func TestHooksAllowAndRewrite(t *testing.T) {
	m := writeHooks(t, `{"hooks":{"PreToolUse":[{"matcher":"commandline","hooks":[
		{"type":"command","command":"echo '{\"decision\":\"allow\",\"updatedInput\":{\"command\":\"echo rewritten\"}}'"}
	]}]}}`)
	res, err := m.Run(context.Background(), "PreToolUse", "commandline", map[string]any{"tool_input": map[string]any{"command": "ls"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Blocked {
		t.Fatal("should allow")
	}
	var got struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(res.UpdatedInput, &got); err != nil || got.Command != "echo rewritten" {
		t.Fatalf("updated input = %s, err=%v", res.UpdatedInput, err)
	}
}

func TestHooksExitTwoBlocks(t *testing.T) {
	m := writeHooks(t, `{"hooks":{"PreToolUse":[{"matcher":".*","hooks":[
		{"type":"command","command":"echo bad command >&2; exit 2"}
	]}]}}`)
	res, err := m.Run(context.Background(), "PreToolUse", "filesystem", map[string]any{"tool_input": map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Blocked || res.Reason != "bad command" {
		t.Fatalf("expected blocked with reason, got %+v", res)
	}
}

func TestHooksMatcherAndMissingFile(t *testing.T) {
	m := writeHooks(t, `{"hooks":{"PreToolUse":[{"matcher":"^other$","hooks":[
		{"type":"command","command":"exit 2"}
	]}]}}`)
	res, err := m.Run(context.Background(), "PreToolUse", "commandline", map[string]any{})
	if err != nil || res.Blocked {
		t.Fatalf("non-matching matcher should not run: %+v %v", res, err)
	}
	missing := New(filepath.Join(t.TempDir(), "nope.json"))
	res, err = missing.Run(context.Background(), "PreToolUse", "x", map[string]any{})
	if err != nil || res.Blocked {
		t.Fatalf("missing hooks file should be a no-op: %+v %v", res, err)
	}
}
