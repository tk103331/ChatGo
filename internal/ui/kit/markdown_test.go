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
