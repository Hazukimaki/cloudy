package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
)

func (a *app) roomBodyHeight() float32 { return min(max(a.winHeight()-290, 100), 380) }

func (a *app) roomChatTabs() {
	c := &a.together.chat
	ui.Row().Style(s.Justify(s.Center), s.Shrink(0), s.Margin(0, 0, 10, 0)).Children(func() {
		by(func() int { return min(c.unread, 100) }, func(n int) {
			label := "聊聊"
			if n > 99 {
				label += " 99+"
			} else if n > 0 {
				label += fmt.Sprintf(" %d", n)
			}
			a.segmented(func() int { return c.tab }, func(i int) {
				c.tab = i
				if i == 1 {
					c.unread = 0
					a.roomHistory(false)
				}
			}, "队列", label)
		})
	})
}

func (a *app) roomChatView(ink paneInk) {
	c := &a.together.chat
	scroll := ui.NewScrollState()
	// Follow the tail only if the listener wasn't reading further up.
	ui.Watch(scroll.MaxY, func(y, prev float32) {
		if y > prev && scroll.Y() >= prev-2 {
			scroll.ScrollTo(0, y)
		}
	})
	ui.ScrollView().TrackScroll(scroll).Style(s.Height(a.roomBodyHeight), s.Padding(4, 20, 10, 20), s.Gap(12)).Children(func() {
		when(func() bool { return c.cursor != "" }, func() {
			ui.Row().Style(s.Justify(s.Center), s.Shrink(0)).Children(func() {
				settingAction(ink, ink.muted, func() string {
					if c.olderFailed {
						return "重试加载更早消息"
					}
					return "加载更早消息"
				}, nil, false, false).OnClick(func() { a.roomHistory(true) })
			})
		})
		when(func() bool { return len(c.messages) == 0 }, func() {
			ui.Text(now(func() string {
				if c.loaded {
					return "暂无动态和消息"
				}
				if c.failures > 0 {
					return "暂时无法加载，稍后自动重试"
				}
				return "正在加载…"
			})).Style(s.FontSize(13), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(24, 0, 0, 0))
		})
		ui.For(now(func() []music.MultiChatMessage { return c.messages }), messageKey, func(m music.MultiChatMessage) {
			if m.Type == 3 {
				ui.Text(m.Text).Style(s.Shrink(0), s.FontSize(12), s.TextColor(ink.muted), s.TextAlign(s.Center))
				return
			}
			ui.Row().Style(s.Shrink(0), s.Gap(10)).Children(func() {
				a.avatar(now(func() string {
					if a.profile != nil && a.profile.ID == m.UID {
						return a.myImage()
					}
					return a.together.musers[m.UID].ImageURL
				}), 28, ink.hover)
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(now(func() string {
							if name := a.togetherMultiUserName(m.UID); name != "" {
								return name
							}
							return "听众 " + m.UID
						})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						ui.Text(time.UnixMilli(m.Time).Format("15:04")).Style(s.FontSize(11), s.TextColor(ink.faint), s.Shrink(0))
					})
					ui.Text(m.Text).Style(s.FontSize(13), s.TextColor(ink.text))
				})
			})
		})
	})
}
