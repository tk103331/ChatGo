package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"chatgo/pkg/models"
)

func TestMobileViewRendersMessageSourceBadges(t *testing.T) {
	a := testApp()
	now := time.Now()
	a.conv.Messages = []models.Message{
		{ID: "u-plain", Role: "user", Content: "桌面输入", Timestamp: now},
		{
			ID: "u-sel", Role: "user", Content: "划词输入", Timestamp: now,
			Source: &models.MessageSource{Kind: models.SourceSelection, Label: "Safari"},
		},
		{
			ID: "u-ch", Role: "user", Content: "渠道输入", Timestamp: now,
			Source: &models.MessageSource{Kind: models.SourceChannel, Label: "研发飞书群", Detail: "feishu"},
		},
		{
			ID: "u-mcp", Role: "user", Content: "协议输入", Timestamp: now,
			Source: &models.MessageSource{Kind: models.SourceMCP, Label: "MCP"},
		},
	}
	a.screen = screenChat
	tr := ui.NewTester(a.view, 390, 844)
	for range 3 {
		tr.Frame()
	}
	for _, want := range []string{"Safari", "研发飞书群", "MCP"} {
		if !tr.HasText(want) {
			t.Fatalf("mobile view missing source badge %q; texts=%v", want, tr.Texts())
		}
	}
}
