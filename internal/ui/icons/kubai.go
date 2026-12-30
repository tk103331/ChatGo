package icons

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/yldm-tech/mygo-kubai-icons/kubai"
)

var kubaiEnabled atomic.Bool

func init() {
	kubaiEnabled.Store(true)
}

// SetKubaiEnabled toggles layered Kubai icons across the UI at runtime.
// When disabled, DrawKubai falls back to classic embedded Lucide SVGs.
func SetKubaiEnabled(on bool) {
	kubaiEnabled.Store(on)
}

// KubaiEnabled reports whether layered Kubai icons are currently enabled.
func KubaiEnabled() bool {
	return kubaiEnabled.Load()
}

// Kubai returns the layered, hover-animated Kubai icon mapped to a ChatGo
// icon name, or nil when no Kubai mapping exists. Only referenced constructors
// are listed here so the Go linker dead-code-eliminates unused icons.
func Kubai(name string) *kubai.Icon {
	switch name {
	case "message-square", "chat":
		return kubai.MessageSquare()
	case "messages-square", "channel", "channels":
		return kubai.MessagesSquare()
	case "users", "room":
		return kubai.Users()
	case "clock", "auto":
		return kubai.Clock()
	case "columns-2":
		return kubai.Columns()
	case "board", "kanban":
		return kubai.Kanban()
	case "bot", "agent":
		return kubai.BotSparkle()
	case "bot-plain", "agents":
		return kubai.Bot()
	case "brain", "skill", "memory":
		return kubai.Brain()
	case "book-open", "knowledge":
		return kubai.BookOpen()
	case "book-marked", "prompts":
		return kubai.BookMarked()
	case "layout-grid", "mcp", "blocks":
		return kubai.Blocks()
	case "chart-column", "stats":
		return kubai.ChartBar()
	case "settings":
		return kubai.Settings()
	case "sun":
		return kubai.Sun()
	case "moon":
		return kubai.Moon()
	case "palette":
		return kubai.Palette()
	case "appearance":
		return kubai.Appearance()
	case "quick", "command":
		return kubai.Command()
	case "models", "sparkles":
		return kubai.Sparkles()
	case "context", "layers":
		return kubai.Layers()
	case "voice", "mic":
		return kubai.Mic()
	case "wrench", "tools":
		return kubai.Wrench()
	case "computeruse", "laptop-sparkle":
		return kubai.LaptopSparkle()
	case "monitor":
		return kubai.Monitor()
	case "plugins", "puzzle":
		return kubai.Puzzle()
	case "browser", "compass":
		return kubai.Compass()
	case "remote", "wifi":
		return kubai.Wifi()
	case "system", "sliders-horizontal":
		return kubai.Sliders()
	case "experimental", "flask":
		return kubai.Flask()
	case "data", "database":
		return kubai.Database()
	case "archive":
		return kubai.Archive()
	case "history":
		return kubai.History()
	case "folder":
		return kubai.Folder()
	case "file-text":
		return kubai.FileText()
	case "file":
		return kubai.File()
	case "globe":
		return kubai.Globe()
	case "code":
		return kubai.FileCode()
	case "terminal":
		return kubai.Terminal()
	case "git-branch":
		return kubai.GitBranch()
	case "git-fork":
		return kubai.GitFork()
	case "folder-git-2", "folder-open":
		return kubai.FolderOpen()
	case "image":
		return kubai.Image()
	case "pencil":
		return kubai.Pencil()
	case "eye":
		return kubai.Eye()
	case "play":
		return kubai.Play()
	case "copy":
		return kubai.Copy()
	case "lock":
		return kubai.Lock()
	case "lock-open":
		return kubai.LockOpen()
	case "save":
		return kubai.Save()
	case "circle-alert":
		return kubai.CircleAlert()
	case "wifi-off":
		return kubai.WifiOff()
	case "trash", "trash-2":
		return kubai.Trash()
	case "calendar":
		return kubai.Calendar()
	case "activity":
		return kubai.Activity()
	case "trending-up":
		return kubai.TrendingUp()
	case "banknote", "cost":
		return kubai.Banknote()
	case "wand":
		return kubai.Wand()
	case "shield":
		return kubai.Shield()
	case "hard-drive":
		return kubai.HardDrive()
	case "download":
		return kubai.Download()
	case "share":
		return kubai.Share()
	case "server":
		return kubai.Server()
	case "inbox":
		return kubai.Inbox()
	case "circle-check":
		return kubai.CircleCheck()
	case "triangle-alert":
		return kubai.TriangleAlert()
	case "circle-x":
		return kubai.CircleX()
	case "info":
		return kubai.Info()
	case "search":
		return kubai.Search()
	case "star":
		return kubai.Star()
	case "bell":
		return kubai.Bell()
	case "arrow-down":
		return kubai.ArrowDown()
	case "arrow-up":
		return kubai.ArrowUp()
	case "chevron-down":
		return kubai.ChevronDown()
	case "chevron-left":
		return kubai.ChevronLeft()
	case "chevron-right":
		return kubai.ChevronRight()
	case "circle":
		return kubai.Circle()
	case "external-link":
		return kubai.ExternalLink()
	case "eye-off":
		return kubai.EyeOff()
	case "key-round":
		return kubai.KeyRound()
	case "layout-panel-left", "panel-left", "panel-right":
		return kubai.Sidebar()
	case "maximize":
		return kubai.Maximize()
	case "move":
		return kubai.Move()
	case "refresh-cw":
		return kubai.Sync()
	case "reply":
		return kubai.Reply()
	case "rows-2":
		return kubai.Rows()
	case "square":
		return kubai.Stop()
	case "send":
		return kubai.Send()
	}
	return kubaiAgentExtra(name)
}

// DrawKubai renders a layered Kubai icon when Kubai icons are enabled and name
// is mapped, falling back to the embedded Lucide SVG otherwise. Active icons
// render in kubai.Color strength; resting inactive icons render in kubai.Soft
// and animate smoothly when hovered.
func DrawKubai(c *ui.Context, name string, size float32, accent ui.Color, active, hovered bool) ui.Element {
	if kubaiEnabled.Load() {
		if ic := Kubai(name); ic != nil {
			variant := kubai.Soft
			if active {
				variant = kubai.Color
			}
			el := ic.View(c, kubai.Options{
				Size:     size,
				Color:    accent,
				Variant:  variant,
				Hovered:  hovered,
				NoShadow: size <= 18,
			})
			if name == "panel-right" {
				el.TransformOrigin(0.5, 0.5).Scale(-1, 1)
			}
			return el
		}
	}
	if svg, ok := Get(lucideFallbackName(name)); ok {
		return ui.Icon(c, svg).Size(size, size).TextColor(accent)
	}
	return ui.Box(c).Size(size, size)
}

// DrawSVG renders svg as a layered Kubai icon when Kubai icons are enabled and
// svg maps to a Kubai icon, otherwise drawing svg directly with Lucide styling.
// This lets shared buttons, toolbars and pickers upgrade seamlessly and respect
// the user's Kubai icon toggle at runtime.
func DrawSVG(c *ui.Context, svg *ui.SVG, size float32, accent ui.Color, active, hovered bool) ui.Element {
	if kubaiEnabled.Load() {
		if name := NameOf(svg); name != "" {
			if ic := Kubai(name); ic != nil {
				variant := kubai.Soft
				if active {
					variant = kubai.Color
				}
				return ic.View(c, kubai.Options{
					Size:     size,
					Color:    accent,
					Variant:  variant,
					Hovered:  hovered,
					NoShadow: size <= 18,
				})
			}
		}
	}
	if svg != nil {
		return ui.Icon(c, svg).Size(size, size).TextColor(accent)
	}
	return ui.Box(c).Size(size, size)
}

// lucideFallbackName maps semantic Kubai icon keys to an embedded Lucide SVG
// name so toggling Kubai icons off never leaves an empty placeholder.
func lucideFallbackName(name string) string {
	if _, ok := Get(name); ok {
		return name
	}
	switch name {
	case "chat", "messages-square", "channel", "channels", "voice", "mic":
		return "message-square"
	case "room":
		return "users"
	case "auto", "calendar":
		return "clock"
	case "board", "kanban":
		return "columns-2"
	case "agent", "bot-plain", "agents":
		return "bot"
	case "skill", "memory":
		return "brain"
	case "book-open", "knowledge", "book-marked", "prompts":
		return "file-text"
	case "mcp", "blocks", "plugins", "puzzle":
		return "layout-grid"
	case "stats", "activity", "trending-up", "banknote", "cost":
		return "chart-column"
	case "appearance":
		return "palette"
	case "quick", "command":
		return "key-round"
	case "models", "sparkles", "wand":
		return "star"
	case "context", "layers":
		return "rows-2"
	case "tools":
		return "wrench"
	case "computeruse", "laptop-sparkle", "monitor":
		return "maximize"
	case "browser", "compass", "remote", "wifi":
		return "globe"
	case "system", "experimental", "flask":
		return "sliders-horizontal"
	case "data", "database", "hard-drive", "server":
		return "save"
	case "archive", "inbox", "folder-open":
		return "folder"
	case "code":
		return "terminal"
	case "trash", "trash-2":
		return "x"
	case "shield":
		return "lock"
	case "download":
		return "arrow-down"
	case "share":
		return "external-link"
	case "bell":
		return "info"
	case "send":
		return "arrow-up"
	case "panel-right":
		return "panel-left"
	case "bot-heart", "astronaut", "ufo", "cat", "dog", "bird", "whale", "ghost":
		return "bot"
	case "lightbulb", "atom", "crown", "flame", "gem", "trophy", "coffee", "leaf", "gamepad":
		return "star"
	case "bug", "cpu", "workflow", "rocket":
		return "terminal"
	case "shield-check", "scale":
		return "lock"
	case "feather":
		return "pencil"
	case "camera", "video":
		return "image"
	case "music", "headphones", "mail", "megaphone":
		return "message-square"
	case "graduation-cap", "microscope", "telescope", "target":
		return "search"
	case "briefcase":
		return "folder"
	}
	return name
}

// DrawKubaiPreview always renders the layered Kubai icon for name (ignoring
// the global KubaiEnabled toggle), for side-by-side style previews in Settings.
func DrawKubaiPreview(c *ui.Context, name string, size float32, accent ui.Color, active, hovered bool) ui.Element {
	if ic := Kubai(name); ic != nil {
		variant := kubai.Soft
		if active {
			variant = kubai.Color
		}
		return ic.View(c, kubai.Options{
			Size:     size,
			Color:    accent,
			Variant:  variant,
			Hovered:  hovered,
			NoShadow: size <= 18,
		})
	}
	return DrawLucidePreview(c, name, size, accent)
}

// DrawLucidePreview always renders the classic linear Lucide SVG for name
// (ignoring the global KubaiEnabled toggle), for side-by-side style previews.
func DrawLucidePreview(c *ui.Context, name string, size float32, color ui.Color) ui.Element {
	if svg, ok := Get(lucideFallbackName(name)); ok {
		return ui.Icon(c, svg).Size(size, size).TextColor(color)
	}
	return ui.Box(c).Size(size, size)
}

// DrawKubaiBadge renders a Kubai icon centered inside a soft tinted badge,
// giving page headers, KPI tiles, avatars and empty states a unified visual anchor.
func DrawKubaiBadge(c *ui.Context, name string, boxSize, iconSize float32, accent ui.Color, active, hovered bool) ui.Element {
	radius := boxSize * 0.28
	if boxSize >= 56 {
		radius = boxSize / 2
	}
	bgAlpha := float32(0.11)
	borderAlpha := float32(0.24)
	if hovered {
		bgAlpha = 0.16
		borderAlpha = 0.42
	}
	return ui.Box(c).Size(boxSize, boxSize).Shrink(0).Radius(radius).
		Background(accent.Alpha(bgAlpha)).Border(1, accent.Alpha(borderAlpha)).
		Center().Children(func() {
		DrawKubai(c, name, iconSize, accent, active, hovered)
	})
}
