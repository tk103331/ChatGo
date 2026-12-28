package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"chatgo/pkg/models"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/kit"
	mtheme "chatgo/internal/ui/theme"
	mcore "chatgo/internal/ui/uikit"
	usagestore "chatgo/internal/usage"
)

// statsRange is the default number of local calendar days.
const statsRange = 30

type statsView struct {
	period int
	metric int
	query  string
	order  int
}

func (v statsView) days() int {
	switch v.period {
	case 1:
		return 1
	case 2:
		return 7
	case 3:
		return 90
	}
	return statsRange
}

type modelUsageKey struct{ provider, model string }
type modelUsageRow struct {
	modelUsageKey
	input, output, cached, total, calls, aux int
	cost                                     float64
	unpriced                                 bool
}

// dayUsage is the tokens and sessions recorded for one calendar day.
type dayUsage struct {
	day       time.Time
	input     int
	output    int
	total     int
	cached    int
	reasoning int
	cost      float64
	sessions  int
	messages  int
}

// statsSummary aggregates every stored conversation.
type statsSummary struct {
	sessions   int
	messages   int
	input      int
	output     int
	total      int
	cached     int
	reasoning  int
	cost       float64
	auxCalls   int
	auxTokens  int
	activeDays int
	days       []dayUsage
	models     []statCount
	tools      int
	rows       []modelUsageRow
	unpriced   int
	loadErr    string
}

// statCount is one labelled share of the total.
type statCount struct {
	name  string
	value int
}

// statsCache memoizes the aggregate until a conversation changes.
type statsCache struct {
	built      bool
	convN      int
	auxVersion uint64
	store      *usagestore.Store
	start      time.Time
	summary    statsSummary
}

func (cw *ChatWindow) computeStats() statsSummary {
	return cw.statsAt(time.Now())
}

func (cw *ChatWindow) statsAt(now time.Time) statsSummary {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	n := cw.statsView.days()
	start, end := today.AddDate(0, 0, 1-n), today.AddDate(0, 0, 1)
	version := cw.usageStore.Revision()
	cache := &cw.statsCache
	count := len(cw.convs) + len(cw.taskConvs)
	if cache.built && cache.convN == count && cache.start == start && len(cache.summary.days) == n && cache.store == cw.usageStore && cache.auxVersion == version {
		return cache.summary
	}
	out := statsSummary{days: make([]dayUsage, n)}
	index := make(map[time.Time]int, n)
	for i := range out.days {
		d := start.AddDate(0, 0, i)
		out.days[i].day = d
		index[d] = i
	}
	dayOf := func(ts time.Time) int {
		if ts.Before(start) || !ts.Before(end) {
			return -1
		}
		y, m, d := ts.In(loc).Date()
		return index[time.Date(y, m, d, 0, 0, 0, 0, loc)]
	}
	rows := map[modelUsageKey]*modelUsageRow{}
	active := make([]bool, n)
	add := func(i int, provider, model string, input, output, cached, reasoning, total int, aux bool) {
		if total == 0 {
			total = input + output
		}
		key := modelUsageKey{provider, model}
		r := rows[key]
		if r == nil {
			r = &modelUsageRow{modelUsageKey: key}
			rows[key] = r
		}
		info := cw.modelCapability(provider, model)
		cost := info.Cost(input, cached, output)
		if total > 0 && (input+output == 0 || input > cached && info.InputPricePerM <= 0 || cached > 0 && info.CachedInputPricePerM <= 0 && info.InputPricePerM <= 0 || output > 0 && info.OutputPricePerM <= 0) {
			r.unpriced = true
			out.unpriced++
		}
		r.input += input
		r.output += output
		r.cached += cached
		r.total += total
		r.cost += cost
		r.calls++
		if aux {
			r.aux++
			out.auxCalls++
			out.auxTokens += total
		}
		d := &out.days[i]
		active[i] = true
		d.input += input
		d.output += output
		d.cached += cached
		d.total += total
		d.reasoning += reasoning
		d.cost += cost
	}
	// Count a session once per active day and once across the whole period.
	seen := make([]int, n)
	serial := 0
	for _, group := range [][]models.Conversation{cw.convs, cw.taskConvs} {
		for j := range group {
			conv := &group[j]
			serial++
			used := false
			visit := func(ts time.Time) int {
				if ts.IsZero() {
					ts = conv.CreatedAt
				}
				i := dayOf(ts)
				if i >= 0 && seen[i] != serial {
					seen[i] = serial
					out.days[i].sessions++
					active[i] = true
					used = true
				}
				return i
			}
			for j := range conv.Messages {
				msg := &conv.Messages[j]
				if i := visit(msg.Timestamp); i >= 0 {
					out.days[i].messages++
					out.tools += len(msg.ToolCalls)
				}
			}
			for j := range conv.Turns {
				t := &conv.Turns[j]
				if i := visit(t.StartedAt); i >= 0 {
					add(i, t.Provider, t.Model, t.Input, t.Output, t.Cached, t.Reasoning, t.Total, false)
				}
			}
			if used {
				out.sessions++
			}
		}
	}
	aux, err := cw.usageStore.EntriesBetween(start, end)
	if err != nil {
		out.loadErr = err.Error()
	}
	for _, e := range aux {
		if i := dayOf(e.CreatedAt); i >= 0 {
			add(i, e.Provider, e.Model, e.Input, e.Output, e.Cached, e.Reasoning, e.Input+e.Output, true)
		}
	}
	for i, d := range out.days {
		if active[i] {
			out.activeDays++
		}
		out.messages += d.messages
		out.input += d.input
		out.output += d.output
		out.total += d.total
		out.cached += d.cached
		out.reasoning += d.reasoning
		out.cost += d.cost
	}
	modelUsage := map[string]int{}
	for _, row := range rows {
		out.rows = append(out.rows, *row)
		if row.model != "" {
			modelUsage[row.model] += row.total
		}
	}
	sort.Slice(out.rows, func(i, j int) bool {
		a, b := out.rows[i], out.rows[j]
		if a.total != b.total {
			return a.total > b.total
		}
		if a.provider != b.provider {
			return a.provider < b.provider
		}
		return a.model < b.model
	})
	for name, n := range modelUsage {
		out.models = append(out.models, statCount{name: name, value: n})
	}
	sort.Slice(out.models, func(i, j int) bool {
		if out.models[i].value != out.models[j].value {
			return out.models[i].value > out.models[j].value
		}
		return out.models[i].name < out.models[j].name
	})
	if len(out.models) > 6 {
		out.models = out.models[:6]
	}

	cw.statsCache = statsCache{built: true, convN: count, start: start, store: cw.usageStore, auxVersion: version, summary: out}
	return out
}

// statsPage shows usage statistics and daily charts.
func (cw *ChatWindow) statsPage(c *mgo.Context) {
	u := mcore.Density(c).Unit()
	v := &cw.statsView
	sum := cw.computeStats()
	subtitle := sum.days[0].day.Format(time.DateOnly) + " 至 " + sum.days[len(sum.days)-1].day.Format(time.DateOnly) + " · 本地时间 · 会话、任务与辅助调用"

	pageShell(c, "统计", subtitle, func() {
		kit.SegmentedControl(c, &v.period, []kit.Segment{{Label: "近 30 天"}, {Label: "今天"}, {Label: "近 7 天"}, {Label: "近 90 天"}}, kit.SegmentedControlOptions{Label: "统计范围"})
		if kit.Button(c, "刷新", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("refresh-cw")}).Clicked() {
			cw.statsCache = statsCache{}
			cw.invalidate()
		}
	}, func() {
		// Recompute if the user switched period in the header just now.
		sum = cw.computeStats()
		mgo.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			mgo.Column(c).FillWidth().Gap(u*3).Padding(0, 0, u*6, 0).Children(func() {
				if sum.loadErr != "" {
					inlineBanner(c, mcore.SeverityError, "辅助用量加载失败，请刷新重试。"+sum.loadErr)
				}
				if sum.unpriced > 0 {
					inlineBanner(c, mcore.SeverityWarning, fmt.Sprintf("%d 条记录缺少定价或输入输出明细，费用仅包含可估算部分。", sum.unpriced))
				}
				cw.statsCards(c, sum)
				cw.statsTokenChart(c, sum)
				cardRows(c, managementColumns(c), 2, func(i int) {
					if i == 0 {
						cw.statsSessionChart(c, sum)
					} else {
						cw.statsModelChart(c, sum)
					}
				})
				cw.statsDetails(c, sum)
			})
		})
	})
}

// statsCards shows the headline totals as a row of metric cards.
func (cw *ChatWindow) statsCards(c *mgo.Context, sum statsSummary) {
	cards := []struct {
		label string
		value string
		hint  string
	}{
		{"会话数", fmt.Sprintf("%d", sum.sessions), fmt.Sprintf("%d 条消息", sum.messages)},
		{"总 Token", formatCount(sum.total), fmt.Sprintf("↑%s ↓%s 缓存%s", formatCount(sum.input), formatCount(sum.output), formatCount(sum.cached))},
		{"估算成本", formatCost(sum.cost), fmt.Sprintf("含辅助调用 %d 次 / %s", sum.auxCalls, formatCount(sum.auxTokens))},
		{"活跃天数", fmt.Sprintf("%d / %d", sum.activeDays, len(sum.days)), "含辅助调用"},
		{"工具调用", fmt.Sprintf("%d", sum.tools), "累计调用次数"},
	}
	cols := 5
	if w, _ := c.Size(); w < 1180 {
		cols = 3
		if w < 900 {
			cols = 2
		}
	}
	cardRows(c, cols, len(cards), func(i int) {
		card := cards[i]
		cw.statsCard(c, card.label, card.value, card.hint)
	})
}

// statsCard renders one metric tile.
func (cw *ChatWindow) statsCard(c *mgo.Context, label, value, hint string) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	mgo.Column(c).Grow(1).MinWidth(0).Background(k.Surface).Radius(mtheme.CardRadius).
		BorderWidth(mtheme.BorderWidth).BorderColor(k.Border).Padding(u * 3).Gap(u / 2).Children(func() {
		mgo.Text(c, label).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted).SingleLine()
		mgo.Text(c, value).FontSize(mcore.FontSize(c, mtheme.H2Size)).FontWeight(600).SingleLine()
		mgo.Text(c, hint).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
	})
}

// statsTokenChart draws daily input/output token consumption.
func (cw *ChatWindow) statsTokenChart(c *mgo.Context, sum statsSummary) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	labels := make([]string, len(sum.days))
	in := make([]float64, len(sum.days))
	out := make([]float64, len(sum.days))
	for i, d := range sum.days {
		labels[i] = d.day.Format("01-02")
		in[i] = float64(d.input)
		out[i] = float64(d.output)
	}
	mgo.Column(c).FillWidth().Background(k.Surface).Radius(mtheme.CardRadius).
		BorderWidth(mtheme.BorderWidth).BorderColor(k.Border).Padding(u * 3).Gap(u * 2).Children(func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Justify(mgo.SpaceBetween).Wrap().Gap(u).Children(func() {
			mgo.Text(c, "每日趋势").FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600)
			kit.SegmentedControl(c, &cw.statsView.metric, []kit.Segment{{Label: "每日 Token"}, {Label: "每日估算成本"}}, kit.SegmentedControlOptions{Label: "趋势指标"})
		})
		if cw.statsView.metric == 1 {
			for i, d := range sum.days {
				in[i] = d.cost
			}
			kit.BarChart(c, labels, []kit.ChartSeries{{Name: "成本", Values: in}}, kit.BarChartOptions{Frame: kit.ChartFrame{Label: "每日估算成本", Height: 220}, Format: formatCost})
			return
		}
		kit.BarChart(c, labels, []kit.ChartSeries{
			{Name: "输入", Values: in},
			{Name: "输出", Values: out},
		}, kit.BarChartOptions{
			Frame:   kit.ChartFrame{Label: "每日 Token 消耗", Height: 220},
			Stacked: true,
			Format:  func(v float64) string { return formatCount(int(v)) },
		})
	})
}

// statsSessionChart draws daily session counts as a line chart.
func (cw *ChatWindow) statsSessionChart(c *mgo.Context, sum statsSummary) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	labels := make([]string, len(sum.days))
	vals := make([]float64, len(sum.days))
	for i, d := range sum.days {
		labels[i] = d.day.Format("01-02")
		vals[i] = float64(d.sessions)
	}
	mgo.Column(c).Grow(1).MinWidth(0).Background(k.Surface).Radius(mtheme.CardRadius).
		BorderWidth(mtheme.BorderWidth).BorderColor(k.Border).Padding(u * 3).Gap(u * 2).Children(func() {
		cw.statsSectionTitle(c, "每日会话数", "每天按会话去重")
		kit.BarChart(c, labels, []kit.ChartSeries{{Name: "会话", Values: vals}}, kit.BarChartOptions{
			Frame:  kit.ChartFrame{Label: "每日会话数", Height: 180},
			Format: func(v float64) string { return fmt.Sprintf("%.0f", v) },
		})
	})
}

// statsModelChart lists the most used models and their session counts.
func (cw *ChatWindow) statsModelChart(c *mgo.Context, sum statsSummary) {
	u := mcore.Density(c).Unit()
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Column(c).Grow(1).MinWidth(0).Background(k.Surface).Radius(mtheme.CardRadius).
		BorderWidth(mtheme.BorderWidth).BorderColor(k.Border).Padding(u * 3).Gap(u * 2).Children(func() {
		cw.statsSectionTitle(c, "模型 Token 分布", "同名合并 · 前 6 名")
		if len(sum.models) == 0 {
			mgo.Text(c, "暂无数据").FontSize(caption).TextColor(k.TextMuted)
			return
		}
		var top int
		for _, m := range sum.models {
			top = max(top, m.value)
		}
		// A model that ran but consumed no tokens still appears here, with a
		// zero value; its bar must not divide by zero, which would hand the
		// layout a NaN width and blank the whole page.
		if top == 0 {
			top = 1
		}
		for _, m := range sum.models {
			frac := float32(m.value) / float32(top) * 100
			mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u).Children(func() {
				mgo.Text(c, m.name).FontSize(caption).Width(140).SingleLine()
				mgo.Row(c).Grow(1).Height(u * 2).Radius(u).Background(k.SurfaceHover).Children(func() {
					mgo.Row(c).FillHeight().WidthPercent(frac).Background(k.Accent).Radius(u)
				})
				mgo.Text(c, formatCount(m.value)).FontSize(caption).TextColor(k.TextMuted).
					Width(64).TextAlign(mgo.End).SingleLine()
			})
		}
	})
}

func (v statsView) filteredRows(rows []modelUsageRow) []modelUsageRow {
	words := strings.Fields(strings.ToLower(v.query))
	if len(words) == 0 && v.order == 0 {
		return rows
	}
	filtered := slices.DeleteFunc(slices.Clone(rows), func(r modelUsageRow) bool { return !matchesAllWords(words, r.provider, r.model) })
	if v.order != 0 {
		sort.SliceStable(filtered, func(i, j int) bool {
			if v.order == 1 {
				return filtered[i].cost > filtered[j].cost
			}
			return filtered[i].calls > filtered[j].calls
		})
	}
	return filtered
}

func (cw *ChatWindow) statsDetails(c *mgo.Context, sum statsSummary) {
	v := &cw.statsView
	k := mcore.Tokens(c)
	u := mcore.Unit(c)
	rows := v.filteredRows(sum.rows)
	cardShell(c, "stats:details", func() {
		mgo.Row(c).FillWidth().AlignItems(mgo.Center).Wrap().Gap(u).Children(func() {
			mgo.Text(c, "服务与模型明细 · "+taskCount(len(rows), len(sum.rows))).
				FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600).Grow(1)
			if kit.Button(c, "复制明细", kit.ButtonOptions{Variant: kit.Secondary, Icon: icons.Must("copy"), Disabled: len(rows) == 0}).Clicked() {
				var b strings.Builder
				fmt.Fprintf(&b, "%s 至 %s\n", sum.days[0].day.Format(time.DateOnly), sum.days[len(sum.days)-1].day.Format(time.DateOnly))
				for _, r := range rows {
					fmt.Fprintln(&b, r.title(), r.detail(), r.costText())
				}
				c.WriteClipboard(b.String())
				cw.toast("已复制筛选后的明细", mcore.SeveritySuccess)
			}
		})
		mgo.Row(c).FillWidth().Gap(u * 1.5).AlignItems(mgo.Center).Wrap().Children(func() {
			in := kit.SearchInput(c, &v.query, kit.SearchInputOptions{Label: "查找服务或模型", Placeholder: "查找服务或模型"})
			in.Element.Grow(1).MinWidth(180)
			if c.Shortcut(mgo.Cmd, mgo.KeyF) {
				in.Input.Focus()
			}
			kit.SegmentedControl(c, &v.order, []kit.Segment{{Label: "Token"}, {Label: "成本"}, {Label: "记录数"}}, kit.SegmentedControlOptions{Label: "降序排列"})
		})
		if len(rows) == 0 {
			emptyFilterHint(c, "没有匹配的用量记录")
			return
		}
		for _, r := range rows {
			mgo.Column(c).FillWidth().Gap(u).Children(func() {
				mgo.Box(c).FillWidth().Height(1).Background(k.Border.Alpha(0.6))
				mgo.Row(c).FillWidth().Gap(u).AlignItems(mgo.Center).Children(func() {
					mgo.Text(c, r.title()).FontWeight(500).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
					mgo.Text(c, r.costText()).FontWeight(600).FontFeatures("tnum").TextColor(k.Accent).Shrink(0)
				})
				mgo.Text(c, r.detail()).FontSize(mcore.FontSize(c, mtheme.CaptionSize)).TextColor(k.TextMuted)
			})
		}
	})
}

func (r modelUsageRow) title() string {
	if r.provider == "" {
		r.provider = "未知服务"
	}
	if r.model == "" {
		r.model = "未知模型"
	}
	return r.provider + " / " + r.model
}
func (r modelUsageRow) detail() string {
	return fmt.Sprintf("%d Token · 输入 %d · 输出 %d · 缓存 %d · %d 条记录（含辅助 %d 次）", r.total, r.input, r.output, r.cached, r.calls, r.aux)
}
func (r modelUsageRow) costText() string {
	if r.unpriced {
		if r.cost == 0 {
			return "无法估算"
		}
		return formatCost(r.cost) + "（部分）"
	}
	return formatCost(r.cost)
}

// statsSectionTitle renders a small section heading inside a card.
func (cw *ChatWindow) statsSectionTitle(c *mgo.Context, title, hint string) {
	k := mcore.Tokens(c)
	caption := mcore.FontSize(c, mtheme.CaptionSize)
	mgo.Row(c).FillWidth().AlignItems(mgo.Center).Justify(mgo.SpaceBetween).Children(func() {
		mgo.Text(c, title).FontSize(mcore.FontSize(c, mtheme.H3Size)).FontWeight(600).SingleLine()
		mgo.Text(c, hint).FontSize(caption).TextColor(k.TextMuted).SingleLine()
	})
}

// formatCost renders an estimated USD cost compactly.
func formatCost(v float64) string {
	switch {
	case v <= 0:
		return "$0"
	case v < 0.0001:
		return "<$0.0001"
	case v < 0.01:
		return fmt.Sprintf("$%.4f", v)
	case v < 1:
		return fmt.Sprintf("$%.3f", v)
	default:
		return fmt.Sprintf("$%.2f", v)
	}
}

// formatCount renders a token count with thousands separators and k/M suffixes.
func formatCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 10_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}
