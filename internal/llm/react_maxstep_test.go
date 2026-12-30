package llm

import (
	"errors"
	"strings"
	"testing"

	"chatgo/internal/config"
)

func TestReactWrapRunErrorExceedsMaxSteps(t *testing.T) {
	rc := &ReactClient{maxStep: 120}
	err := rc.wrapRunError("failed to create stream", errors.New("[GraphRunError] exceeds max steps"))
	if err == nil || !strings.Contains(err.Error(), "120 步") || !strings.Contains(err.Error(), "设置 → 工具") {
		t.Fatalf("unexpected wrapped max-steps error: %v", err)
	}

	zero := &ReactClient{}
	err2 := zero.wrapRunError("failed to create stream", errors.New("[GraphRunError] exceeds max steps"))
	if err2 == nil || !strings.Contains(err2.Error(), "120 步") {
		t.Fatalf("expected default max steps %d in error, got: %v", config.DefaultReactAgentMaxStep, err2)
	}

	other := rc.wrapRunError("failed to create stream", errors.New("connection reset"))
	if other == nil || other.Error() != "failed to create stream: connection reset" {
		t.Fatalf("unexpected non-max-step error: %v", other)
	}
}
