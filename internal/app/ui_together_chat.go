package app

import (
	"fmt"
	"slices"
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
					a.refreshRoomHistory(time.Now())
				}
			}, "队列", label)
		})
	})
}

func (a *app) roomChatView(ink paneInk) {
	c := &a.together.chat
	// Empty UIDs are reserved for the history action and empty-state row.
	entries := ui.NewMemoFunc(now(func() []music.MultiChatMessage {
		if len(c.messages) == 0 {
			return []music.MultiChatMessage{{}}
		}
		if c.cursor != "" {
			return append([]music.MultiChatMessage{{Time: -1}}, c.messages...)
		}
		return c.messages
	}), slices.Equal[[]music.MultiChatMessage])
	const actionHeight, gap = 32, 12
	list := ui.List(entries, messageKey, func(m music.MultiChatMessage, _ ui.ListRow) {
		switch {
		case m.Time < 0:
			ui.Row().Style(s.Height(actionHeight), s.Justify(s.Center), s.Shrink(0)).Children(func() {
				settingAction(ink, ink.muted, func() string {
					if c.olderFailed {
						return "重试加载更早消息"
					}
					return "加载更早消息"
				}, nil, false, false).OnClick(func() { a.roomHistory(true) })
			})
		case m.UID == "":
			ui.Text(now(func() string {
				if c.loaded {
					return "暂无动态和消息"
				}
				if c.failures > 0 {
					return "暂时无法加载，稍后自动重试"
				}
				return "正在加载…"
			})).Style(s.FontSize(13), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(24, 0, 0, 0))
		default:
			if m.Type == 3 {
				ui.Text(m.Text).Style(s.Shrink(0), s.FontSize(12), s.TextColor(ink.muted), s.TextAlign(s.Center))
				return
			}
			ui.Row().Style(s.Shrink(0), s.Gap(10)).Children(func() {
				a.avatar(now(func() string {
					if a.profile != nil && a.profile.ID == m.UID {
						return a.myImage()
					}
					if img := a.together.musers[m.UID].ImageURL; img != "" {
						return img
					}
					return m.ImageURL
				}), 28, ink.hover)
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(now(func() string {
							if name := a.togetherMultiUserName(m.UID); name != "" {
								return name
							}
							if m.Name != "" {
								return m.Name
							}
							return "听众 " + m.UID
						})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						ui.Text(time.UnixMilli(m.Time).Format("15:04")).Style(s.FontSize(11), s.TextColor(ink.faint), s.Shrink(0))
					})
					ui.Text(m.Text).Style(s.FontSize(13), s.TextColor(ink.text))
				})
			})
		}
	}).Label("房间消息").Style(s.Height(a.roomBodyHeight), s.Padding(4, 20, 10, 20), s.Gap(gap)).FollowEnd()
	// At offset zero the list normally pins the history button. When a page
	// arrives, keep the former first message in view instead of that button.
	prepend := false
	ui.Watch(func() roomMessageKey {
		rows := entries.Get()
		if rows[0].Time < 0 {
			return messageKey(rows[1])
		}
		return messageKey(rows[0])
	}, func(key, old roomMessageKey) {
		if old.uid == "" || key.time >= old.time {
			return
		}
		if first, _ := list.Visible(); first != 0 {
			return
		}
		for i, row := range entries.Get() {
			if messageKey(row) == old {
				list.ScrollTo(i, s.Start)
				prepend = true
				break
			}
		}
	})
	// Reopening during the closing animation can reuse this same list.
	bottom := true
	follow(func() bool { return a.together.open }, func(open, _ bool) {
		bottom = open
		if open {
			list.ScrollToEnd()
		}
	})
	ui.AfterFrame(func() {
		if prepend && !bottom {
			// ScrollTo takes effect at layout. Restore the space the action occupied.
			list.ScrollBy(-actionHeight - gap)
		}
		prepend = false
		if bottom && a.together.open {
			bottom = false
			list.ScrollToEnd()
		}
	})
}
