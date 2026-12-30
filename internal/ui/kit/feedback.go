package kit

import (
	"time"

	"github.com/ELY-Open-Source/CrychicUI/sound"
	mgo "github.com/egoist/mygo/ui"

	"chatgo/internal/ui/icons"
	"chatgo/internal/ui/theme"
	"chatgo/internal/ui/uikit"
)

// ToastDuration is how long a toast stays before it fades; errors stay until
// they are closed.
const ToastDuration = 5 * time.Second

// ToastMessage is one notice to show over the window.
type ToastMessage struct {
	Severity uikit.Severity
	Message  string
	// Duration is ToastDuration when zero; errors then stay until closed.
	Duration time.Duration
	// Action, when set, is a button in the toast that runs OnAction and
	// closes it: the way a long message offers its details elsewhere.
	Action   string
	OnAction func()
}

// life is how long m stays, or zero to stay until closed.
func (m ToastMessage) life() time.Duration {
	if m.Duration > 0 {
		return m.Duration
	}
	if m.Severity == uikit.SeverityError {
		return 0
	}
	return ToastDuration
}

// toastState is the window's current toast and when it was shown.
type toastState struct {
	msg   ToastMessage
	shown time.Time
	open  bool
}

type toastKey struct{}

func toasts(c *mgo.Context) *toastState {
	return mgo.Local(c.Root(), toastKey{}, func() toastState { return toastState{} })
}

// ShowToast puts m over the window, replacing any toast already there.
func ShowToast(c *mgo.Context, m ToastMessage) {
	*toasts(c) = toastState{msg: m, shown: c.Now(), open: true}
	switch m.Severity {
	case uikit.SeveritySuccess:
		sound.Play(sound.Success)
	case uikit.SeverityWarning:
		sound.Play(sound.Warning)
	case uikit.SeverityError:
		sound.Play(sound.Error)
	default:
		sound.Play(sound.Notify)
	}
	c.Invalidate()
}

func severityKubaiName(s uikit.Severity) string {
	switch s {
	case uikit.SeveritySuccess:
		return "circle-check"
	case uikit.SeverityWarning:
		return "triangle-alert"
	case uikit.SeverityError:
		return "circle-x"
	default:
		return "info"
	}
}

// Toaster draws the window's toast, never taking the focus; call it last in
// the view each frame.
func Toaster(c *mgo.Context) {
	q := toasts(c)
	if !q.open {
		return
	}
	k := uikit.Tokens(c)
	u := uikit.Unit(c)
	w, _ := c.Size()
	closed := false
	mgo.Overlay(c, func() {
		stack := mgo.Column(c).Absolute().Right(u * 4).Bottom(u * 4).
			AlignItems(mgo.End).PassThrough().Role(mgo.RoleGroup).Label("通知")
		stack.Children(func() {
			closed = toastCard(c, k, u, min(360, w-u*8), q.msg)
		})
	})
	if closed {
		q.open = false
		c.Invalidate()
		return
	}
	if life := q.msg.life(); life > 0 {
		if left := life - c.Now().Sub(q.shown); left > 0 {
			c.After(left)
		} else {
			q.open = false
			c.Invalidate()
		}
	}
}

// toastCard builds the toast and reports a close.
func toastCard(c *mgo.Context, k *mgo.Theme, u, width float32, m ToastMessage) bool {
	tone, _ := uikit.SeverityLook(k, m.Severity)
	card := mgo.Row(c).Width(width).AlignItems(mgo.Center).Gap(u*3).
		Padding(u*2, u*2, u*2, u*4).Radius(theme.PopupRadius).
		Background(k.Surface).Border(theme.BorderWidth, k.Border).
		Role(mgo.RoleStatus).Label(m.Message)
	card.Shadow(0, 4, 12, 0, mgo.RGBA(0, 0, 0, 0.14))
	card.Transition(mgo.ElementTransition{
		Duration: theme.PopupDuration,
		Enter:    &mgo.Motion{Y: 8},
		Exit:     &mgo.Motion{},
	})
	card.Draw(func(p *mgo.Painter, r mgo.Rect) {
		p.Fill(mgo.Rect{X: r.X, Y: r.Y + theme.PopupRadius, W: 3, H: r.H - 2*theme.PopupRadius}, tone, 0)
	})
	closed, acted := false, false
	card.Children(func() {
		icons.DrawKubai(c, severityKubaiName(m.Severity), 20, tone, true, false).Shrink(0)
		mgo.Text(c, m.Message).TextColor(k.Text).Grow(1).Shrink(1).LineHeight(theme.LineHeight)
		if m.Action != "" {
			if Button(c, m.Action, ButtonOptions{Variant: Ghost}).Clicked() {
				acted = true
			}
		}
		x := Button(c, "", ButtonOptions{Variant: Ghost, Icon: icons.Must("x"), Label: "关闭"})
		x.TextColor(k.TextMuted).Padding(0, u)
		if x.Clicked() {
			closed = true
		}
	})
	if card.Shortcut(0, mgo.KeyEscape) {
		closed = true
	}
	if acted {
		if m.OnAction != nil {
			m.OnAction()
		}
		return true
	}
	return closed
}

// Status is a system or item state. The zero value is StatusSuccess.
type Status int

const (
	StatusSuccess Status = iota
	StatusWarning
	StatusError
	StatusOffline
	StatusBusy
)

func (s Status) String() string {
	switch s {
	case StatusSuccess:
		return "success"
	case StatusWarning:
		return "warning"
	case StatusError:
		return "error"
	case StatusOffline:
		return "offline"
	case StatusBusy:
		return "busy"
	}
	return "unknown"
}

// StatusIndicatorOptions configure a StatusIndicator.
type StatusIndicatorOptions struct {
	// Label replaces the status's built-in word, as "数据库在线".
	Label string
}

// StatusIndicator shows a status by its own shape and a word, never by color
// alone.
func StatusIndicator(c *mgo.Context, status Status, opts StatusIndicatorOptions) mgo.Element {
	k := uikit.Tokens(c)
	u := uikit.Unit(c)
	label := opts.Label
	if label == "" {
		label = statusWord(status)
	}
	var tone mgo.Color
	var iconName string
	switch status {
	case StatusSuccess:
		tone, iconName = k.Success, "circle-check"
	case StatusWarning:
		tone, iconName = k.Warning, "triangle-alert"
	case StatusError:
		tone, iconName = k.Danger, "circle-x"
	case StatusOffline:
		tone, iconName = k.TextMuted, "wifi-off"
	case StatusBusy:
		tone = k.Accent
	}
	row := mgo.Row(c).MinWidth(0).AlignItems(mgo.Center).Gap(u * 1.5).Role(mgo.RoleStatus).Label(label)
	row.Children(func() {
		if status == StatusBusy {
			uikit.Spinner(c, uikit.SpinnerOptions{Size: 14, Color: tone, Label: label})
		} else {
			icons.DrawKubai(c, iconName, 16, tone, status != StatusOffline, false).Shrink(0)
		}
		mgo.Text(c, label).TextColor(k.TextMuted).
			FontSize(uikit.FontSize(c, theme.CaptionSize)).MinWidth(0).SingleLine().Ellipsis("…")
	})
	return row
}

func statusWord(s Status) string {
	switch s {
	case StatusSuccess:
		return "正常"
	case StatusWarning:
		return "警告"
	case StatusError:
		return "异常"
	case StatusOffline:
		return "离线"
	case StatusBusy:
		return "进行中"
	}
	return ""
}
