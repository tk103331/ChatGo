package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/plugin"
	mcore "chatgo/internal/ui/uikit"
	"chatgo/internal/usage"
	"chatgo/pkg/models"
	mgo "github.com/egoist/mygo/ui"
)

func TestStatsLocalRange(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 8, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	w := testWindow()
	w.statsView.period = 1
	w.convs = []models.Conversation{{Messages: []models.Message{{Timestamp: start.Add(-time.Second)}, {Timestamp: start, ToolCalls: []models.ToolCall{{ID: "tool"}}}, {Timestamp: end}}, Turns: []models.Turn{{StartedAt: start.AddDate(0, 0, -100), Total: 888}, {StartedAt: end.Add(-time.Second), Provider: "one", Model: "unknown", Input: 7}, {StartedAt: end, Total: 999}}}}
	w.taskConvs = []models.Conversation{{Turns: []models.Turn{{StartedAt: start, Provider: "two", Model: "unknown", Total: 5}}}}
	s := w.statsAt(start)
	if s.total != 12 || s.tools != 1 || s.messages != 1 || s.sessions != 2 || s.activeDays != 1 || s.unpriced != 2 || len(s.rows) != 2 || s.days[0].sessions != 2 {
		t.Fatalf("%+v", s)
	}
	if rows := (statsView{query: "TWO unk"}).filteredRows(s.rows); len(rows) != 1 || rows[0].total != 5 || s.rows[0].total != 7 {
		t.Fatal(rows)
	}
	w.statsView.period = 2
	s = w.statsAt(start)
	if len(s.days) != 7 || s.activeDays != 2 || s.sessions != 2 || s.days[5].sessions != 1 || s.messages != 2 || s.total != 12 {
		t.Fatalf("%+v", s)
	}
	w.statsView.period = 1
	if got := w.statsAt(end); got.total != 999 || got.tools != 0 {
		t.Fatal(got)
	}
}

func TestStatsProviderCostOrder(t *testing.T) {
	w := testWindow()
	now := time.Now()
	w.cfg.ModelCaps = []config.ModelCapability{{Model: "a::custom", InputPricePerM: 1}, {Model: "b::custom", InputPricePerM: 10}}
	w.convs = []models.Conversation{{Turns: []models.Turn{{StartedAt: now, Provider: "a", Model: "custom", Input: 2000000}, {StartedAt: now, Provider: "b", Model: "custom", Input: 1000000}}}}
	s := w.statsAt(now)
	rows := (statsView{order: 1}).filteredRows(s.rows)
	if len(rows) != 2 || s.cost != 12 || rows[0].cost != 10 || s.rows[0].provider != "a" {
		t.Fatal(rows)
	}
}

func TestStatsAuxRefresh(t *testing.T) {
	w := testWindow()
	db, err := usage.Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	w.usageStore = db
	now := time.Now()
	w.statsAt(now)
	if err := db.Record(usage.Entry{Input: 1000, Output: 1, Model: "gpt-4o", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if s := w.statsAt(now); s.auxCalls != 1 || s.total != 1001 || s.cost <= 0 || s.sessions != 0 || s.activeDays != 1 {
		t.Fatal(s)
	}
	if err := db.Clear(); err != nil {
		t.Fatal(err)
	}
	if s := w.statsAt(now); s.total != 0 {
		t.Fatal(s)
	}
	db.Close()
	w.statsCache.built = false
	if s := w.statsAt(now); s.loadErr == "" {
		t.Fatal("read failure was hidden")
	}
}

func TestStatsSwitchPeriod(t *testing.T) {
	w := testWindow()
	w.section = sectionStats
	tr := mgo.NewTester(w.view, 820, 650)
	settleUI(tr)
	for _, label := range []string{"今天", "每日估算成本", "近 90 天"} {
		if err := tr.Click(label); err != nil {
			t.Fatal(err, tr.Texts())
		}
		settleUI(tr)
	}
	if len(w.statsCache.summary.days) != 90 || w.statsView.metric != 1 {
		t.Fatal(w.statsView)
	}
}

func TestSkillFindAndRescan(t *testing.T) {
	home := isolateHome(t)
	dir := filepath.Join(home, ".chatgo", "skills")
	for _, name := range []string{"apple", "berry"} {
		d := filepath.Join(dir, name)
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	w := testWindow()
	w.section = sectionSkill
	tr := mgo.NewTester(w.view, 820, 650)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyF)
	settleUI(tr)
	tr.Type("BERRY .chatgo")
	settleUI(tr)
	if w.skills.fileBody != "berry" || len(w.filteredSkills()) != 1 {
		t.Fatal(w.skills.query, tr.Texts())
	}
	if err := os.WriteFile(w.skills.sel, []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click("重新扫描"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if w.skills.fileBody != "updated" {
		t.Fatal(w.skills.fileBody)
	}
	w.setSkillEnabled(w.skills.sel, false)
	w.skills.filter = 1
	if len(w.filteredSkills()) != 0 {
		t.Fatal("disabled skill shown")
	}
	w.skills.filter = 2
	if len(w.filteredSkills()) != 1 {
		t.Fatal("missing disabled skill")
	}
}

func TestSkillPreviewAndRollback(t *testing.T) {
	home := isolateHome(t)
	w := testWindow()
	w.cfg.SkillsEnabled = []string{"a", "b"}
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), []byte(strings.Repeat("x", 200000)), 0600); err != nil {
		t.Fatal(err)
	}
	w.setSkillEnabled("a", false)
	if !slices.Equal(w.cfg.SkillsEnabled, []string{"a", "b"}) || len(w.cfg.SkillsKnown) != 0 {
		t.Fatal("failed to roll back")
	}
	if body, err := skillPreview(home, ".chatgo"); err != nil || !strings.Contains(body, "128 KiB") || len(body) > 132000 {
		t.Fatal(err, len(body))
	}
	if _, err := skillPreview(home, "../outside"); err == nil {
		t.Fatal("escaped preview root")
	}
}

func TestPluginDraftUI(t *testing.T) {
	w := testWindow()
	infos := []plugin.Info{{ID: "a", Name: "First", Settings: []plugin.SettingField{{Key: "name", Label: "名称"}}}, {ID: "b", Name: "Second", Settings: []plugin.SettingField{{Key: "name", Label: "名称"}}}}
	w.pluginSettingsFor(infos[0])["name"] = "pending"
	tr := mgo.NewTester(func(c *mgo.Context) {
		mcore.Use(c, mcore.Settings{})
		mgo.Row(c).Fill().Children(func() { w.pluginList(c, infos); w.pluginDetail(c, infos) })
	}, 720, 520)
	settleUI(tr)
	for _, name := range []string{"Second", "First", "撤销更改"} {
		if err := tr.Click(name); err != nil {
			t.Fatal(err, tr.Texts())
		}
		settleUI(tr)
		if name == "Second" && (w.pluginUI.selected != "b" || tr.HasText("撤销更改")) {
			t.Fatal(tr.Texts())
		}
		if name == "First" && w.pluginUI.drafts["a"]["name"] != "pending" {
			t.Fatal("missing draft")
		}
	}
	if tr.HasText("撤销更改") || w.pluginUI.drafts["a"] != nil {
		t.Fatal(tr.Texts())
	}
}

func TestPluginFiltersAndDrafts(t *testing.T) {
	w := testWindow()
	a := plugin.Info{ID: "a", Status: plugin.StatusError, Author: "Test Author", Counts: plugin.Counts{MCPServers: 1}, Settings: []plugin.SettingField{{Key: "name", Default: "old"}}}
	b := a
	b.ID = "b"
	b.Status = plugin.StatusLoaded
	if got := filterPlugins([]plugin.Info{a, b}, "installed", "AUTHOR mcp", 3); len(got) != 1 || got[0].ID != "a" {
		t.Fatal(got)
	}
	w.pluginSettingsFor(a)["name"] = "draft"
	w.pluginSettingsFor(b)["name"] = "other"
	if w.pluginSettingsFor(a)["name"] != "draft" {
		t.Fatal("lost draft")
	}
	delete(w.pluginUI.drafts, a.ID)
	if w.pluginSettingsFor(a)["name"] != "old" || w.pluginSettingsFor(b)["name"] != "other" {
		t.Fatal("discard changed other draft")
	}
}
