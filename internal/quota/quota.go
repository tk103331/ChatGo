// Package quota aggregates the current month's estimated model spend per
// provider and compares it with configured monthly budgets.
package quota

import (
	"sort"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/usage"
	"chatgo/pkg/models"
)

// Row is one provider's monthly usage summary.
type Row struct {
	Provider string
	Input    int
	Output   int
	Cached   int
	Cost     float64
	Budget   float64
	Calls    int
}

// Remaining returns budget - cost (0 when no budget is set).
func (r Row) Remaining() float64 {
	if r.Budget <= 0 {
		return 0
	}
	return r.Budget - r.Cost
}

// Percent returns cost/budget*100, or 0 when no budget is set.
func (r Row) Percent() float64 {
	if r.Budget <= 0 {
		return 0
	}
	return r.Cost / r.Budget * 100
}

// Monthly computes provider rows for the calendar month containing now.
func Monthly(cfg *config.Config, convs []models.Conversation, aux []usage.Entry, now time.Time) []Row {
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 1, 0)
	inMonth := func(t time.Time) bool {
		return !t.IsZero() && !t.Before(start) && t.Before(end)
	}
	rows := map[string]*Row{}
	get := func(provider string) *Row {
		r := rows[provider]
		if r == nil {
			r = &Row{Provider: provider}
			if cfg != nil {
				for _, p := range cfg.Providers {
					if p.Name == provider {
						r.Budget = p.MonthlyBudgetUSD
						break
					}
				}
			}
			rows[provider] = r
		}
		return r
	}
	for i := range convs {
		for _, t := range convs[i].Turns {
			if !inMonth(t.StartedAt) {
				continue
			}
			provider := t.Provider
			if provider == "" {
				provider = convs[i].Provider
			}
			if provider == "" {
				provider = "unknown"
			}
			model := t.Model
			if model == "" {
				model = convs[i].Model
			}
			info := config.ModelCapabilityInfo{}
			if cfg != nil {
				info = cfg.LookupModelCapability(provider, model)
			}
			cost := info.Cost(t.Input, t.Cached, t.Output)
			r := get(provider)
			r.Input += t.Input
			r.Output += t.Output
			r.Cached += t.Cached
			r.Cost += cost
			r.Calls++
		}
	}
	for _, e := range aux {
		if !inMonth(e.CreatedAt) {
			continue
		}
		provider := e.Provider
		if provider == "" {
			provider = "unknown"
		}
		info := config.ModelCapabilityInfo{}
		if cfg != nil {
			info = cfg.LookupModelCapability(provider, e.Model)
		}
		r := get(provider)
		r.Input += e.Input
		r.Output += e.Output
		r.Cached += e.Cached
		r.Cost += info.Cost(e.Input, e.Cached, e.Output)
		r.Calls++
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Cost != out[j].Cost {
			return out[i].Cost > out[j].Cost
		}
		return out[i].Provider < out[j].Provider
	})
	return out
}
