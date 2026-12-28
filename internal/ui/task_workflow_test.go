package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"chatgo/internal/board"
	"chatgo/internal/config"
	"chatgo/pkg/models"
	mgo "github.com/egoist/mygo/ui"
)

func TestTaskSearchCopyAndStop(t *testing.T) {
	isolateHome(t)
	w := testWindow()
	w.section = sectionAuto
	w.cfg.AutoTasks = []config.AutoTask{
		{ID: "1", Name: "日报", Enabled: true, Prompt: "汇总"},
		{ID: "2", Name: "周报", Enabled: true, Prompt: "统计 Sales", Workspace: "/work/shop", LastNote: "失败: timeout", ConvID: "old", LastRun: time.Now()},
	}
	tr := mgo.NewTester(w.view, 720, 520)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyF)
	settleUI(tr)
	tr.Type("sales SHOP")
	settleUI(tr)
	if !tr.HasText("周报") || tr.HasText("日报") || !tr.HasText("重试") || !tr.HasText("失败: timeout") {
		t.Fatalf("query=%q %v", w.autoFilter.query, tr.Texts())
	}
	if err := tr.Click("复制"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if !w.autoTaskEditorOpen || w.autoForm.enabled || w.autoForm.editingID != "" || w.autoForm.name != "周报 副本" {
		t.Fatalf("wrong template: %+v", w.autoForm)
	}
	if !w.saveAutoTask() {
		t.Fatal(w.errDetail)
	}
	copy := w.cfg.AutoTasks[2]
	if copy.ConvID != "" || copy.LastNote != "" || !copy.LastRun.IsZero() || copy.ID == "2" || copy.Enabled || copy.Prompt != "统计 Sales" {
		t.Fatalf("copy=%+v", copy)
	}
	w.autoTaskEditorOpen = false
	w.autoFilter = taskFilter{status: 1}
	w.autoRunning = map[string]bool{}
	w.markAutoRunning("2", "session")
	stopped := false
	w.setLocalRunStop("session", func() { stopped = true })
	settleUI(tr)
	if err := tr.Click("停止"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if !stopped {
		t.Fatal("stop did not reach the active session")
	}
}

func TestTaskSettingsRollback(t *testing.T) {
	home := isolateHome(t)
	if err := os.WriteFile(filepath.Join(home, ".chatgo"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := testWindow()
	w.cfg.AutoTasks = []config.AutoTask{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
	w.setAutoTaskEnabled(0, true)
	if w.cfg.AutoTasks[0].Enabled {
		t.Fatal("enabled after failed save")
	}
	w.deleteAutoTask(0)
	w.confirm.action()
	if len(w.cfg.AutoTasks) != 2 || w.cfg.AutoTasks[0].ID != "a" {
		t.Fatal("deleted after failed save")
	}
	if !nextRun(config.Schedule{Kind: "weekly", Weekday: 7}, time.Now()).IsZero() {
		t.Fatal("invalid weekday should not run")
	}
}

func TestBoardSearchEditAndDelete(t *testing.T) {
	isolateHome(t)
	w := testWindow()
	w.section = sectionBoard
	store := board.NewStore(filepath.Join(t.TempDir(), "board.json"))
	w.board.store = store
	if _, err := store.AddCard("不要修改", "", "", ""); err != nil {
		t.Fatal(err)
	}
	card, err := store.AddCard("目标卡片", "原说明", "/work/docs", "agent:Writer")
	if err != nil {
		t.Fatal(err)
	}
	tr := mgo.NewTester(w.view, 720, 520)
	settleUI(tr)
	tr.Key(mgo.Cmd, mgo.KeyF)
	settleUI(tr)
	tr.Type("docs writer")
	settleUI(tr)
	if tr.HasText("不要修改") || !tr.HasText("目标卡片") {
		t.Fatalf("query=%q %v", w.board.filter.query, tr.Texts())
	}
	if err := tr.Click("编辑"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if !w.board.editOpen || w.board.edit.ID != card.ID {
		t.Fatal("wrong editor")
	}
	w.board.edit.Title = "已修改"
	w.board.edit.Body = "第一行\n第二行"
	if _, err := store.Update(card.ID, func(c *board.Card) { c.ConvID = "new"; c.Column = board.ColumnReview; c.Error = "失败" }); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if err := tr.Click("保存卡片"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	saved := w.board.cards[1]
	if saved.Title != "已修改" || saved.Body != "第一行\n第二行" || saved.ConvID != "new" || saved.Column != board.ColumnReview || saved.Error != "失败" {
		t.Fatalf("edit overwrote live state: %+v", saved)
	}
	w.syncBoardCardOnReply(&models.Conversation{ID: "old", CardID: card.ID}, &models.Message{Content: "迟到的回复"}, nil, false)
	if w.board.cards[1].ConvID != "new" || w.board.cards[1].Error == "" {
		t.Fatal("stale reply replaced current run")
	}
	if err := tr.Click("待验收"); err != nil {
		t.Fatal(err)
	}
	settleUI(tr)
	if err := tr.Click("删除"); err != nil {
		t.Fatalf("%v %v", err, tr.Texts())
	}
	settleUI(tr)
	if !w.confirm.open || len(w.board.cards) != 2 {
		t.Fatal("deleted before confirmation")
	}
	w.confirm.action()
	if len(w.board.cards) != 1 || w.board.cards[0].Title != "不要修改" {
		t.Fatal("wrong card deleted")
	}
}
