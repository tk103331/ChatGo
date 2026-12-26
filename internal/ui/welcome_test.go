package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/theme"
	"chatgo/pkg/models"
)

func TestHomeRecentRowsAlign(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("project-", 8))
	cw := worktreeWindow(t, dir)
	cw.mode, cw.density = modeHome, theme.Compact
	cw.create.workspacePicked = true // the project name appears only in the list
	cw.convGit.info[dir] = &convGitInfo{Project: &Project{Main: dir}}
	day := time.Date(2020, 12, 18, 12, 0, 0, 0, time.Local)
	cw.convs = []models.Conversation{
		{ID: "1", Title: strings.Repeat("很长的标题", 12), Workspace: dir, CreatedAt: day},
		{ID: "2", Title: "独立对话", CreatedAt: day.AddDate(0, 0, -1)},
		{ID: "3", Title: "项目对话", Workspace: dir, CreatedAt: day.AddDate(0, 0, -2)},
	}
	for _, width := range []int{520, 1000} {
		tr := cw.tester(width, 700, "展开最近会话")
		if tr.HasText("独立对话") {
			t.Fatal("recent conversations should start collapsed")
		}
		if err := tr.Click("最近会话"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tr.Frame()
		}
		find := func(text string) mgo.Rect {
			t.Helper()
			r, ok := tr.Find(text)
			if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > float32(width) {
				t.Fatalf("invalid bounds for %q at width %d: %+v, %v", text, width, r, tr.Texts())
			}
			return r
		}
		a, b, c := find(cw.convs[0].Title), find("独立对话"), find("项目对话")
		if a.X != b.X || b.X != c.X || b.Y-a.Y != c.Y-b.Y || b.Y-a.Y < a.H {
			t.Fatalf("recent titles are not evenly spaced: %+v %+v %+v", a, b, c)
		}
		project, date := find(filepath.Base(dir)), find("12月18日")
		if a.X+a.W > project.X || project.X+project.W > date.X || date.X != find("12月17日").X {
			t.Fatalf("columns overlap or dates shifted: title=%+v project=%+v date=%+v", a, project, date)
		}
		if err := tr.Click("收起最近会话"); err != nil {
			t.Fatal(err)
		}
		tr.Frame()
		if tr.HasText("独立对话") {
			t.Fatal("collapse did not hide recent conversations")
		}
	}
}

func TestHomeRecentScrollAndOpen(t *testing.T) {
	cm, err := models.NewConversationManagerAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw := testWindow()
	cw.convManager = cm
	for i := 1; i <= 11; i++ {
		conv := workspaceConv(t, cm, fmt.Sprintf("记录 %d", i), "")
		cw.convs = append(cw.convs, *conv)
	}
	tr := mgo.NewTester(cw.view, 1000, 700)
	frames := func() {
		for range 4 {
			tr.Frame()
		}
	}
	frames()
	if err := tr.Click("展开最近会话"); err != nil {
		t.Fatal(err)
	}
	frames()
	first, ok := tr.Find("记录 1")
	if !ok || tr.HasText("记录 11") {
		t.Fatalf("unexpected recent list: %v", tr.Texts())
	}
	tr.Scroll(first.X+5, first.Y+5, 0, 600)
	frames()
	if err := tr.Click("记录 10"); err != nil {
		t.Fatal(err)
	}
	frames()
	if cw.mode != modeChat || cw.cur == nil || cw.cur.ID != cw.convs[9].ID {
		t.Fatalf("wrong conversation after scrolling: %+v", cw.cur)
	}
}
