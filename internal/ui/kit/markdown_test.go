package kit

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestMarkdownMixedWrappingAndLinks(t *testing.T) {
	code := "```go\n" + strings.Repeat("longLine ", 15) + "\n```"
	var wrapped, plain, preview float32
	var opened []string
	tr := mgo.NewTester(func(c *mgo.Context) {
		SetLinkOpener(c, func(url string) { opened = append(opened, "chat") })
		SetPreviewLinkOpener(c, func(url string) { opened = append(opened, "preview") })
		mgo.Column(c).Fill().Children(func() {
			wrapped = MarkdownView(c, code, MarkdownViewOptions{WrapCode: true}).FillWidth().Bounds().H
			plain = MarkdownView(c, code).FillWidth().Bounds().H
			preview = MarkdownPreview(c, code).FillWidth().Bounds().H
			MarkdownPreview(c, "See [Document](https://example.org)")
			MarkdownView(c, "See [Reply](https://example.org)")
		})
	}, 320, 900)
	for range 4 {
		tr.Frame()
	}
	if wrapped <= plain || plain <= 0 || plain != preview {
		t.Fatalf("wrong code block heights: wrapped=%v plain=%v preview=%v", wrapped, plain, preview)
	}
	for _, label := range []string{"Document", "Reply"} {
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(opened, ",") != "preview,chat" {
		t.Fatalf("link handlers: %v, browser: %v", opened, tr.OpenedURLs())
	}
}

func TestMarkdownMermaidRendering(t *testing.T) {
	src := "前置说明\n\n```mermaid\ngraph TD\n  A[Start] --> B[Done]\n```\n\n后置说明"
	segs := splitMermaidBlocks(src)
	if len(segs) != 3 || segs[0].mermaid || !segs[1].mermaid || segs[2].mermaid {
		t.Fatalf("unexpected segments: %+v", segs)
	}
	if !strings.Contains(segs[1].text, "A[Start] --> B[Done]") {
		t.Fatalf("unexpected mermaid body: %q", segs[1].text)
	}

	tr := mgo.NewTester(func(c *mgo.Context) {
		mgo.Column(c).Fill().Children(func() {
			MarkdownView(c, src).FillWidth()
		})
	}, 480, 640)
	for range 3 {
		tr.Frame()
	}
	for _, want := range []string{"前置说明", "Mermaid 图表", "复制源码", "后置说明"} {
		if !tr.HasText(want) {
			t.Fatalf("expected %q in rendered markdown; texts=%v", want, tr.Texts())
		}
	}
}

