package workspace

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// A message center belongs to one window or modal surface. The SDK renders
// its toasts in an overlay, outside the layout and without taking focus.
type messageCenter struct {
	toaster *ui.Toaster
	cx      *core.Scope
}

func newMessageCenter(cx *core.Scope) *messageCenter {
	t := ui.NewToaster(cx)
	t.Limit = 1
	return &messageCenter{toaster: t, cx: cx}
}

func (m *messageCenter) node() core.Node {
	return ui.Toasts{
		Toaster: m.toaster, Placement: ui.ToastTop, Inset: 28, Polite: true,
		CloseLabel: "关闭消息", TestID: "messages",
		StyleFunc: paint(m.cx, func(p palette) core.Style {
			return core.Style{Background: p.surface, Color: p.ink, BorderColor: p.border,
				CornerRadius: m.cx.Theme().Radius, BackdropFilters: []core.Filter{}}
		}),
	}
}

func (m *messageCenter) show(id, text string, kind ui.ToastType, duration time.Duration) {
	if text == "" {
		m.dismiss(id)
		return
	}
	m.toaster.Show(ui.ToastContent{ID: id, Type: kind, Title: text, Duration: duration})
}

func (m *messageCenter) dismiss(id string) { m.toaster.Dismiss(id) }

func (m *messageCenter) success(id, text string) {
	m.show(id, text, ui.ToastSuccess, 4*time.Second)
}

func (m *messageCenter) warning(id, text string) {
	m.show(id, text, ui.ToastWarning, 7*time.Second)
}

func (m *messageCenter) failure(id, text string) {
	m.show(id, text, ui.ToastError, 8*time.Second)
}
