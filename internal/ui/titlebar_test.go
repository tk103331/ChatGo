package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"chatgo/pkg/models"
)

func TestTitleBarMetricsAndAlignment(t *testing.T) {
	h, l, r := titleBarMetrics(mgo.TitleBar{Height: 40, Left: 72}, 4)
	if h != 40 {
		t.Fatalf("height = %v, want 40", h)
	}
	if l != 88 {
		t.Fatalf("leftPad = %v, want 88 (72 + 16)", l)
	}
	if r != 12 {
		t.Fatalf("rightPad = %v, want 12", r)
	}

	h2, l2, r2 := titleBarMetrics(mgo.TitleBar{}, 4)
	if h2 != titleBarHeight || l2 != 12 || r2 != 12 {
		t.Fatalf("fullscreen/zero metrics = (%v,%v,%v), want (%v,12,12)", h2, l2, r2, titleBarHeight)
	}

	cw := testWindow()
	cw.mode = modeChat
	cw.cur = &models.Conversation{ID: "c1", Title: "新会话"}
	tr := mgo.NewTester(cw.view, 1000, 700)
	tr.SetTitleBar(mgo.TitleBar{Height: 40, Left: 72, Bottom: 27})
	tr.Frame()
	brand, ok := tr.Find("ChatGo")
	if !ok {
		t.Fatalf("title bar missing ChatGo brand; texts=%v", tr.Texts())
	}
	if brand.X < 72+16 {
		t.Fatalf("brand X=%v too close to traffic lights (left=72)", brand.X)
	}
	centerY := brand.Y + brand.H/2
	if centerY < 17 || centerY > 23 {
		t.Fatalf("brand centerY=%v not vertically centered in 40px title bar", centerY)
	}
}
