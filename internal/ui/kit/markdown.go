package kit

import (
	"strings"

	"github.com/ELY-Open-Source/CrychicUI/diagram"
	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/theme"
)

// Options owns caches that cannot be copied. Keep one per rendering mode
// so a wrapped chat reply cannot change a file preview or a later code block.
type markdownMode struct{ wrap, preview bool }

func markdownOptions(c *mgo.Context, mode markdownMode) *markdown.Options {
	o := *mgo.Local(c.Root(), mode, func() *markdown.Options {
		return &markdown.Options{WrapCode: mode.wrap}
	})
	// DefaultTheme derives every color from the window theme, so the view
	// follows ui.LightTheme and ui.DarkTheme with nothing set here.
	th := markdown.DefaultTheme(c.Theme())
	th.CodeFont = theme.MonoFont
	o.Theme = th
	o.OnLink = func(url string) {
		if mode.preview {
			if h := previewLinkOpener(c); h != nil {
				h(url)
				return
			}
		}
		if h := linkOpener(c); h != nil {
			h(url)
			return
		}
		c.OpenURL(url)
	}
	return o
}

// linkOpener returns the window's link handler, which shows a link in the
// app's web view rather than the desktop browser; nil keeps the browser.
func linkOpener(c *mgo.Context) func(string) {
	v := mgo.Local(c.Root(), "chatgo.linkopener", func() func(string) { return nil })
	if v == nil {
		return nil
	}
	return *v
}

// SetLinkOpener hands the window's Markdown views their link handler. Passing
// nil restores the desktop browser.
func SetLinkOpener(c *mgo.Context, fn func(string)) {
	v := mgo.Local(c.Root(), "chatgo.linkopener", func() func(string) { return nil })
	if v != nil {
		*v = fn
	}
}

// previewLinkOpener is the preview column's link handler, tried before the
// window's own; nil falls back to it.
func previewLinkOpener(c *mgo.Context) func(string) {
	v := mgo.Local(c.Root(), "chatgo.previewlinkopener", func() func(string) { return nil })
	if v == nil {
		return nil
	}
	return *v
}

// SetPreviewLinkOpener hands the preview column's Markdown views their link
// handler. Passing nil restores the window's own.
func SetPreviewLinkOpener(c *mgo.Context, fn func(string)) {
	v := mgo.Local(c.Root(), "chatgo.previewlinkopener", func() func(string) { return nil })
	if v != nil {
		*v = fn
	}
}

// MarkdownPreview shows finished Markdown whose links open in the preview's
// web view, rendering fenced mermaid blocks natively via CrychicUI/diagram.
func MarkdownPreview(c *mgo.Context, src string) mgo.Element {
	return renderMarkdownWithMermaid(c, src, markdownOptions(c, markdownMode{preview: true}))
}

// MarkdownViewOptions configure a MarkdownView.
type MarkdownViewOptions struct {
	// WrapCode wraps long code lines rather than scrolling them sideways.
	WrapCode bool
}

// MarkdownView shows finished Markdown, following the window's theme. Links
// open in the desktop browser, and fenced mermaid blocks render natively.
func MarkdownView(c *mgo.Context, src string, opts ...MarkdownViewOptions) mgo.Element {
	if len(opts) > 1 {
		panic("kit: MarkdownView takes at most one options")
	}
	o := markdownOptions(c, markdownMode{wrap: len(opts) == 1 && opts[0].WrapCode})
	return renderMarkdownWithMermaid(c, src, o)
}

type markdownSegment struct {
	text    string
	mermaid bool
}

// splitMermaidBlocks separates fenced ```mermaid / ~~~mermaid blocks from
// surrounding Markdown. Unclosed fences remain plain Markdown.
func splitMermaidBlocks(src string) []markdownSegment {
	if (!strings.Contains(src, "```") && !strings.Contains(src, "~~~")) ||
		!strings.Contains(strings.ToLower(src), "mermaid") {
		return nil
	}
	lines := strings.Split(src, "\n")
	var segs []markdownSegment
	var mdBuf strings.Builder
	hasMermaid := false

	flushMD := func() {
		if mdBuf.Len() == 0 {
			return
		}
		text := strings.TrimSpace(mdBuf.String())
		mdBuf.Reset()
		if text != "" {
			segs = append(segs, markdownSegment{text: text})
		}
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if indent <= 3 && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			fenceCh := trimmed[0]
			fenceLen := 0
			for fenceLen < len(trimmed) && trimmed[fenceLen] == fenceCh {
				fenceLen++
			}
			info := strings.TrimSpace(trimmed[fenceLen:])
			lang := strings.ToLower(strings.Fields(info + " ")[0])
			if fenceLen >= 3 && lang == "mermaid" {
				// Find matching closing fence.
				end := -1
				for j := i + 1; j < len(lines); j++ {
					cl := strings.TrimSpace(lines[j])
					if len(cl) >= fenceLen && strings.Trim(cl, string(fenceCh)) == "" {
						end = j
						break
					}
				}
				if end != -1 {
					code := strings.TrimSpace(strings.Join(lines[i+1:end], "\n"))
					if code != "" {
						flushMD()
						segs = append(segs, markdownSegment{text: code, mermaid: true})
						hasMermaid = true
						i = end
						continue
					}
				}
			}
		}
		if mdBuf.Len() > 0 {
			mdBuf.WriteByte('\n')
		}
		mdBuf.WriteString(line)
	}
	if !hasMermaid {
		return nil
	}
	flushMD()
	return segs
}

func renderMarkdownWithMermaid(c *mgo.Context, src string, o *markdown.Options) mgo.Element {
	segs := splitMermaidBlocks(src)
	if len(segs) == 0 {
		return markdown.View(c, src, o).MinWidth(0)
	}
	k := c.Theme()
	u := k.Space(1)
	caption := k.Rem(0.8)
	return mgo.Column(c).FillWidth().MinWidth(0).Gap(u * 2).Children(func() {
		for idx, seg := range segs {
			if !seg.mermaid {
				markdown.View(c.Key(idx), seg.text, o).FillWidth().MinWidth(0)
				continue
			}
			mgo.Column(c.Key(idx)).FillWidth().MinWidth(0).Padding(u*3).Gap(u*2).
				Radius(theme.CardRadius).Background(k.Surface).
				Border(theme.BorderWidth, k.Border).Children(func() {
				mgo.Row(c).FillWidth().AlignItems(mgo.Center).Gap(u * 1.5).Children(func() {
					icons.DrawKubai(c, "sparkles", 15, k.Accent, true, false).Shrink(0)
					mgo.Text(c, "Mermaid 图表").FontSize(caption).FontWeight(600).
						TextColor(k.TextMuted).Grow(1)
					copyBtn := mgo.ButtonBase(c).Padding(u*0.75, u*2).Gap(u).
						AlignItems(mgo.Center).Radius(theme.ControlRadius).
						Cursor(mgo.CursorPointer).Label("复制源码")
					if copyBtn.Hovered() {
						copyBtn.Background(k.SurfaceHover)
					}
					copyBtn.Children(func() {
						icons.DrawKubai(c, "copy", 14, k.TextMuted, false, copyBtn.Hovered()).Shrink(0)
						mgo.Text(c, "复制源码").FontSize(caption).TextColor(k.TextMuted)
					})
					if copyBtn.Clicked() {
						c.WriteClipboard(seg.text)
						sound.Play(sound.Success)
					}
				})
				diagram.Mermaid(c, seg.text, diagram.MermaidOptions{
					Failed: "Mermaid 图表渲染失败",
				})
			})
		}
	})
}

// MarkdownStream shows Markdown while it streams in, revealing it by word as
// it arrives.
func MarkdownStream(c *mgo.Context, src string) mgo.Element {
	return markdown.Stream(c, src, markdownOptions(c, markdownMode{})).MinWidth(0)
}

// CodeBlockOptions configure a CodeBlock.
type CodeBlockOptions struct {
	// Language picks the highlighting, as "go" or "python".
	Language string
	// Wrap wraps long lines rather than scrolling them sideways.
	Wrap bool
}

// CodeBlock shows code with a language label, highlighting and a copy button.
//
// It wraps the code in a fence and hands it to the Markdown view, which
// highlights code blocks incrementally and gives them their copy button.
func CodeBlock(c *mgo.Context, code string, opts CodeBlockOptions) mgo.Element {
	var b strings.Builder
	b.WriteString("```")
	b.WriteString(opts.Language)
	b.WriteByte('\n')
	b.WriteString(code)
	if !strings.HasSuffix(code, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString("```")
	o := markdownOptions(c, markdownMode{wrap: opts.Wrap})
	return markdown.View(c, b.String(), o).MinWidth(0)
}
