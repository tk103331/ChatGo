package quota

import (
	"testing"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/usage"
	"chatgo/pkg/models"
)

func TestMonthlyQuota(t *testing.T) {
	now := time.Now()
	cfg := &config.Config{Providers: []config.Provider{{Name: "p", MonthlyBudgetUSD: 10}}}
	conv := models.Conversation{Provider: "p", Model: "gpt-4o-mini", Turns: []models.Turn{
		{Provider: "p", Model: "gpt-4o-mini", Input: 1_000_000, Output: 0, StartedAt: now},
		{Provider: "p", Model: "gpt-4o-mini", Input: 1_000_000, Output: 0, StartedAt: now.AddDate(0, -2, 0)},
	}}
	aux := []usage.Entry{{Provider: "p", Model: "gpt-4o-mini", Input: 1_000_000, CreatedAt: now}}
	rows := Monthly(cfg, []models.Conversation{conv}, aux, now)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.Budget != 10 || r.Calls != 2 {
		t.Fatalf("row = %+v", r)
	}
	if r.Cost <= 0 || r.Remaining() <= 0 {
		t.Fatalf("cost/remaining wrong: %+v", r)
	}
}
