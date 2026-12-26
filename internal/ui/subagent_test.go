package ui

import (
	"strings"
	"testing"

	"chatgo/pkg/models"
)

func TestSubagentDepthGuard(t *testing.T) {
	cw := testWindow()
	parent := &models.Conversation{ID: "p1"}
	run := cw.subagentTool(&builtinToolEnv{depth: 2}, parent)
	_, err := run(t.Context(), `{"task":"do something"}`)
	if err == nil || !strings.Contains(err.Error(), "嵌套过深") {
		t.Fatalf("expected depth guard error, got %v", err)
	}
	run = cw.subagentTool(&builtinToolEnv{depth: 0}, parent)
	_, err = run(t.Context(), `{}`)
	if err == nil || !strings.Contains(err.Error(), "缺少必填参数 task") {
		t.Fatalf("expected missing task error, got %v", err)
	}
}
