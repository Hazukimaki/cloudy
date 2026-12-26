package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// togetherDialog is the panel of 一起听, flown out of the row of the song
// menu, or the avatars of the bar and Now Playing, that opened it: to
// start, waiting for the other member, or listening together.
func (a *app) togetherDialog() {
	t := &a.together
	a.dialog("together", 0.2, &t.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(340), s.TextColor(ink.text))
		panel.Children(func() {
			type at struct{ in, multi, connected bool }
			by(func() at { return at{t.in, t.multi, t.room.Connected} }, func(is at) {
				switch {
				case !is.in:
					a.togetherStartView(ink)
				case is.multi:
					a.togetherMultiRoomView(ink)
				case !is.connected:
					a.togetherWaitView(ink)
				default:
					a.togetherRoomView(ink)
				}
			})
		})
	})
	a.togetherEndDialog()
}

// togetherStartView offers the ways in: an invitation found on the
// clipboard, the friends to invite, a link to send or one to paste.
func (a *app) togetherStartView(ink paneInk) {
	t := &a.together
	dialogHeader(ink, "一起听", now(func() string {
		name := ""
		if t.song != nil {
			name = t.song.Name
		} else if tr := a.pl.Current(); tr != nil {
			name = tr.Name
		}
		sub := "和一位好友同时听，谁都能切歌"
		if a.togetherUseMulti() {
			sub = "和多位好友一起听，大家轮流点歌"
		}
		if name != "" {
			sub = "从《" + name + "》开始，" + sub
		}
		return sub
	}), func() { t.open = false })
	ui.Column().Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		when(func() bool { return a.hasTwoTogether() && a.hasMultiTogether() }, func() {
			ui.Row().Style(s.Justify(s.Center), s.Margin(0, 0, 8, 0)).Children(func() {
				a.segmented(
					func() int { return t.createMode },
					func(i int) { t.createMode = i },
					"双人", "多人",
				).Label("一起听模式")
			})
		})
		when(func() bool { return t.clip != "" }, func() {
			ui.Row().Style(s.Padding(10, 10, 10, 12), s.Gap(10), s.Radius(14), s.Align(s.Center),
				s.Background(pal.accent.Alpha(0.1)), s.Margin(0, 0, 6, 0)).Children(func() {
				ui.Icon(iconTogether).Style(square(16), s.Shrink(0), s.TextColor(pal.accent))
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("剪贴板里有一起听邀请").Style(s.FontSize(13), s.FontWeight(600))
					ui.Text("加入后，列表换成房间里的").Style(s.FontSize(11.5), s.TextColor(ink.muted))
				})
				by(func() bool { return t.busy != "" }, func(busy bool) {
					settingAction(ink, pal.accent, "加入", nil, busy, false).OnClick(func() { a.togetherJoin(t.clip) })
				})
			})
		})
		a.togetherFriends(ink)
		menuLine(ink)
		a.menuRow(menuAction{label: "复制邀请链接", icon: iconLink}, false, true, ink).OnClick(func() {
			if t.busy != "" {
				return
			}
			if a.togetherUseMulti() {
				a.togetherMultiCreate(t.song, "")
			} else {
				a.togetherCreate(t.song, "")
			}
		})
		by(func() bool { return t.pasting }, func(pasting bool) {
			if !pasting {
				a.menuRow(menuAction{label: "粘贴链接加入…", icon: iconClipboard}, false, true, ink).OnClick(func() { t.pasting = true })
				return
			}
			ui.Row().Style(s.Height(36), s.Margin(4, 0, 0, 0), s.Padding(0, 4, 0, 14), s.Gap(6), s.Radius(999),
				s.Align(s.Center), s.Background(ink.hover)).Children(func() {
				ready := func() bool { return strings.Contains(t.link, "http") && t.busy == "" }
				join := func() {
					if ready() {
						a.togetherJoin(t.link)
					}
				}
				in := ui.TextInputBase(a.typed(func() *string { return &t.link })).Placeholder("粘贴一起听链接")
				in.AutoFocus()
				in.OnSubmit(join)
				in.Label("一起听链接").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
				by(ready, func(ok bool) {
					settingAction(ink, pal.accent, "加入", nil, !ok, false).OnClick(join)
				})
			})
		})
		by(func() string { return t.busy }, func(busy string) {
			switch busy {
			case "create":
				togetherBusy(ink, "正在建房间…")
			case "join":
				togetherBusy(ink, "正在加入…")
			}
		})
	})
}

// togetherBusy says what is on its way.
func togetherBusy(ink paneInk, msg string) {
	ui.Text(msg).Style(s.FontSize(12), s.TextColor(ink.muted), s.Padding(8, 10, 0, 10))
}

// togetherFriends lists those the listener talks to in private messages,
// to invite: NetEase sends them the invitation.
func (a *app) togetherFriends(ink paneInk) {
	t := &a.together
	when(func() bool { return len(t.friends) > 0 }, func() {
		ui.Text("邀请好友").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(ink.muted), s.Padding(6, 10, 4, 10))
	})
	ui.For(now(func() []music.User { return t.friends }), func(u music.User) string { return u.ID }, func(u music.User) {
		ui.Row().Style(s.Height(44), s.Shrink(0), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(14), s.Align(s.Center)).Children(func() {
			a.avatar(just(u.ImageURL), 28, ink.hover)
			ui.Text(u.Name).Style(s.FontSize(13), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			type at struct{ done, busy bool }
			by(func() at { return at{t.invited[u.ID], t.busy != ""} }, func(is at) {
				label := "邀请"
				if is.done {
					label = "已邀请"
				}
				settingAction(ink, pal.accent, label, nil, is.done || is.busy, false).OnClick(func() { a.togetherInvite(u.ID) })
			})
		})
	})
}

// togetherSeats is the two of a room, side by side, or one by the other's
// empty seat, while the other is not in.
func (a *app) togetherSeats(ink paneInk, joined bool) {
	gap := float32(16)
	if joined {
		gap = 0
	}
	ui.Row().Style(s.Padding(26, 0, 12, 0), s.Gap(gap), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		a.avatar(a.myImage, 46, ink.hover)
		if !joined {
			ui.Box().Style(square(46), s.Radius(999), s.BorderWidth(1.5), s.BorderColor(ink.faint), centered, s.Shrink(0)).Children(func() {
				ui.Icon(iconPlus).Style(square(18), s.TextColor(ink.faint))
			})
			return
		}
		ui.Box().Style(s.Margin(0, 0, 0, -12), s.Shrink(0)).Children(func() {
			a.avatar(a.partnerImage, 46, ink.hover)
		})
	})
}

// togetherWaitView waits for the other member: the link again, to send,
// the friends to invite, and a way out.
func (a *app) togetherWaitView(ink paneInk) {
	a.togetherSeats(ink, false)
	ui.Column().Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		ui.Text("等对方加入").Style(s.FontSize(15), s.FontWeight(700), s.TextAlign(s.Center))
		ui.Text("对方打开链接就能进来，手机和电脑都行").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(0, 0, 12, 0))
		ui.Row().Style(s.Height(36), s.Padding(0, 4, 0, 14), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover)).Children(func() {
			ui.Text(now(func() string { return strings.TrimPrefix(a.togetherLink(false), "https://") })).
				Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			settingAction(ink, pal.accent, "复制", nil, false, false).OnClick(a.togetherCopyLink)
		})
		ui.Box().Style(s.Height(8))
		a.togetherFriends(ink)
		menuLine(ink)
		a.menuRow(menuAction{label: "取消", icon: iconX, danger: true}, false, true, ink).OnClick(a.togetherLeave)
	})
}

// togetherRoomView is the two listening: whether the two are in step, how
// long they have listened, their list, and the way out.
func (a *app) togetherRoomView(ink paneInk) {
	t := &a.together
	a.togetherSeats(ink, true)
	ui.Column().Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		ui.Text(now(func() string { return "和 " + a.togetherPartnerName() + " 一起听" })).
			Style(s.FontSize(15), s.FontWeight(700), s.TextAlign(s.Center), s.SingleLine(true))
		ui.Text(now(func() string {
			if t.unstable {
				return "连接不稳，正在重连"
			}
			return "已同步"
		})).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center))
		tick := ticking(func() time.Duration { return time.Second }, func() bool { return t.in && t.open })
		ui.Text(now(func() string {
			tick()
			return togetherSoFar(time.Since(t.since), t.songs)
		})).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(0, 0, 12, 0))
		by(func() int { return len(a.pl.Queue()) }, func(n int) {
			list := menuAction{label: "共享列表", icon: iconQueue, note: fmt.Sprintf("%d 首", n)}
			a.menuRow(list, false, true, ink).OnClick(func() {
				t.open = false
				if a.pl.Current() != nil {
					a.settingsView.open = false
					a.nowPlaying = true
					a.npPane = paneQueue
				}
			})
		})
		menuLine(ink)
		a.menuRow(menuAction{label: "退出一起听", icon: iconSignOut, danger: true}, false, true, ink).OnClick(a.togetherLeave)
	})
}

// togetherMultiSeats shows the listener and up to three peers in a multi-person room.
func (a *app) togetherMultiSeats(ink paneInk) {
	t := &a.together
	ui.Row().Style(s.Padding(22, 0, 10, 0), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		a.avatar(a.myImage, 42, ink.hover)
		type seats struct {
			peers        [3]music.User
			shown, extra int
		}
		by(func() seats {
			var visible seats
			visible.shown = copy(visible.peers[:], a.togetherMultiPeers())
			visible.extra = max(t.mroom.OnlineCount-1-visible.shown, 0)
			return visible
		}, func(visible seats) {
			if visible.shown == 0 {
				ui.Box().Style(square(42), s.Radius(999), s.Margin(0, 0, 0, 12), s.BorderWidth(1.5), s.BorderColor(ink.faint), centered, s.Shrink(0)).Children(func() {
					ui.Icon(iconPlus).Style(square(16), s.TextColor(ink.faint))
				})
				return
			}
			for _, u := range visible.peers[:visible.shown] {
				ui.Box().Style(square(45), s.Radius(999), s.Margin(0, 0, 0, -11), s.BorderWidth(1.5), s.BorderColor(ink.line), centered, s.Shrink(0)).Children(func() {
					a.avatar(just(u.ImageURL), 42, ink.hover)
				})
			}
			if extra := visible.extra; extra > 0 {
				ui.Box().Style(square(42), s.Radius(999), s.Margin(0, 0, 0, -10), s.Background(ink.hover),
					s.BorderWidth(1.5), s.BorderColor(ink.line), centered, s.Shrink(0)).Children(func() {
					ui.Text(fmt.Sprintf("+%d", extra)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted))
				})
			}
		})
	})
}

// togetherMultiRoomView is the active multi-person room panel: members, link,
// current song controls (switch/like), queued songs (top), invite friends, and leave.
func (a *app) togetherMultiRoomView(ink paneInk) {
	t := &a.together
	tick := ticking(func() time.Duration { return time.Second }, func() bool { return t.in && t.multi && t.open })
	a.togetherMultiSeats(ink)
	ui.Column().Style(s.Padding(0, 14, 0, 14), s.Gap(2), s.Shrink(0)).Children(func() {
		ui.Text(now(func() string {
			n := max(t.mroom.OnlineCount, 1)
			role := "听众"
			if a.togetherMultiIsHost() {
				role = "房主"
			}
			if n <= 1 {
				return "多人一起听（" + role + "）· 等好友加入"
			}
			return fmt.Sprintf("多人一起听（%s）· %d 人在线", role, n)
		})).Style(s.FontSize(15), s.FontWeight(700), s.TextAlign(s.Center), s.SingleLine(true))
		ui.Text(now(func() string {
			tick()
			switch {
			case t.unstable:
				return "连接不稳，正在重连"
			case t.mlocalPaused:
				return "本地已暂停 · " + togetherSoFar(time.Since(t.since), t.songs)
			default:
				return "已同步 · " + togetherSoFar(time.Since(t.since), t.songs)
			}
		})).Style(s.FontSize(12), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(0, 0, 10, 0))
	})

	when(func() bool { return !t.chat.unsupported }, func() {
		a.roomChatTabs()
	})
	when(func() bool { return t.chat.tab == 1 }, func() {
		a.roomChatView(ink)
	}, func() {
		a.roomQueueView(ink, tick)
	})
	ui.Column().Style(s.Padding(0, 14, 16, 14), s.Gap(2), s.Shrink(0)).Children(func() {
		menuLine(ink)
		a.menuRow(menuAction{label: "退出多人一起听", icon: iconSignOut, danger: true}, false, true, ink).OnClick(a.togetherLeave)
	})
}

func (a *app) roomQueueView(ink paneInk, tick func() int) {
	t := &a.together
	// Scroll the variable-length room body so small windows always keep the
	// header and the leave action visible.
	ui.ScrollView().Style(
		s.MaxHeight(a.roomBodyHeight),
		s.Padding(0, 14, 4, 14),
		s.Gap(2),
	).Children(func() {
		// Copyable multi-room invitation link.
		ui.Row().Style(s.Height(36), s.Shrink(0), s.Padding(0, 4, 0, 14), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover), s.Margin(0, 0, 8, 0)).Children(func() {
			ui.Text(now(func() string {
				if link := strings.TrimPrefix(a.togetherLink(false), "https://"); link != "" {
					return link
				}
				return "获取邀请链接中…"
			})).
				Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			settingAction(ink, pal.accent, "复制", nil, false, false).OnClick(a.togetherCopyLink)
		})

		// Local pause resume banner.
		when(func() bool { return t.mlocalPaused }, func() {
			ui.Row().Style(s.Shrink(0), s.Padding(8, 10, 8, 12), s.Gap(8), s.Radius(14), s.Align(s.Center),
				s.Background(pal.accent.Alpha(0.1)), s.Margin(0, 0, 6, 0)).Children(func() {
				ui.Text("本地已暂停，房间仍在继续").Style(s.FontSize(12), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				settingAction(ink, pal.accent, "恢复同步", nil, false, false).OnClick(a.togetherMultiResumeSync)
			})
		})

		// Current playing song & room controls (like / switch).
		when(func() bool { return t.mcur.Song != "" }, func() {
			ui.Row().Style(s.Shrink(0), s.Padding(10, 10, 10, 12), s.Gap(8), s.Radius(14), s.Align(s.Center),
				s.Background(ink.hover), s.Margin(0, 0, 6, 0)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(now(func() string {
						name, _ := a.togetherMultiTrackName(t.mcur.Song)
						return name
					})).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
					ui.Text(now(func() string {
						_, artist := a.togetherMultiTrackName(t.mcur.Song)
						src := a.togetherMultiSongSource(t.mcur)
						switch {
						case src != "" && artist != "":
							return src + " · " + artist
						case src != "":
							return "当前播放 · " + src
						case artist != "":
							return "当前播放 · " + artist
						default:
							return "当前播放"
						}
					})).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true)).Tooltip(now(func() string {
						_, artist := a.togetherMultiTrackName(t.mcur.Song)
						src := a.togetherMultiSongSource(t.mcur)
						switch {
						case src != "" && artist != "":
							return "当前播放 · " + src + " · " + artist
						case src != "":
							return "当前播放 · " + src
						case artist != "":
							return "当前播放 · " + artist
						default:
							return "当前播放"
						}
					}))
				})
				settingAction(ink, pal.accent, func() string {
					if a.togetherMultiLiked(t.mcur) {
						return "已点赞"
					}
					return "点赞"
				}, nil, func() bool {
					return t.busy != "" || a.togetherMultiLiked(t.mcur)
				}, false).OnClick(a.togetherMultiLikeSong)
				when(a.togetherMultiCanSwitch, func() {
					settingAction(ink, pal.accent, "切歌", nil, func() bool { return t.busy != "" }, false).OnClick(a.togetherMultiSwitchSong)
				})
			})
		})

		// Upcoming shared queue with 顶歌 (top song).
		ui.Row().Style(s.Shrink(0), s.Padding(4, 10, 2, 10), s.Align(s.Center)).Children(func() {
			ui.Text(now(func() string {
				if len(t.mqueue) == 0 {
					return "待播列表"
				}
				return fmt.Sprintf("待播列表 (%d)", len(t.mqueue))
			})).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(ink.muted), s.Grow(1))
			ui.Text(now(func() string {
				tick()
				if rem := time.Until(t.mroom.NextAddAt); rem > time.Second {
					return fmt.Sprintf("%d 秒后可点歌", int(rem.Seconds())+1)
				}
				if a.togetherMultiCanAdd() {
					return "右键歌曲可点歌"
				}
				if a.togetherMultiCanTop() {
					return "可顶歌 · 仅房主可切歌"
				}
				return "仅房主可切歌"
			})).Style(s.FontSize(11.5), s.TextColor(ink.muted))
		})
		const rowHeight = 40
		type queueRowKey struct {
			song, biz, rcmd string
			system          bool
		}
		ui.For(now(func() []music.MultiRoomSong { return t.mqueue }), func(ms music.MultiRoomSong) queueRowKey {
			return queueRowKey{song: ms.Song, biz: ms.BizID, rcmd: ms.RcmdUID, system: ms.System}
		}, func(ms music.MultiRoomSong) {
			ui.Row().Style(s.Height(rowHeight), s.Shrink(0), s.Padding(0, 6, 0, 10), s.Gap(8), s.Radius(14), s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(now(func() string {
						name, _ := a.togetherMultiTrackName(ms.Song)
						return name
					})).Style(s.FontSize(12.5), s.SingleLine(true))
					sub := now(func() string {
						_, artist := a.togetherMultiTrackName(ms.Song)
						src := a.togetherMultiSongSource(ms)
						switch {
						case src != "" && artist != "":
							return src + " · " + artist
						case src != "":
							return src
						default:
							return artist
						}
					})
					when(func() bool { return sub() != "" }, func() {
						ui.Text(sub).Style(s.FontSize(11), s.TextColor(ink.muted), s.SingleLine(true)).Tooltip(sub)
					})
				})
				when(func() bool { return a.togetherMultiCanTop() && ms.BizID != "" }, func() {
					settingAction(ink, pal.accent, func() string {
						if a.togetherMultiTopped(ms) {
							return "已顶歌"
						}
						return "顶歌"
					}, nil, func() bool {
						return t.busy != "" || a.togetherMultiTopped(ms)
					}, false).OnClick(func() { a.togetherMultiTopSong(ms) })
				})
				when(func() bool { return a.togetherMultiCanRemove(ms) }, func() {
					settingAction(ink, pal.accent, "删除", nil, func() bool { return t.busy != "" }, true).
						OnClick(func() { a.togetherMultiRemoveSong(ms) })
				})
			})
		})

		a.togetherFriends(ink)
	})
}

// togetherSoFar says how long the two have listened, and to how many songs.
func togetherSoFar(d time.Duration, songs int) string {
	if d < time.Minute {
		return "刚刚开始"
	}
	return fmt.Sprintf("一起听了 %s，%d 首", togetherLength(d), max(songs, 1))
}

// togetherLength says d in hours and minutes: 1 小时 12 分钟.
func togetherLength(d time.Duration) string {
	m := int(d / time.Minute)
	switch {
	case m < 1:
		return "不到 1 分钟"
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// togetherEndDialog says the room ended, and how long the two listened.
func (a *app) togetherEndDialog() {
	t := &a.together
	a.dialog("together-end", 0.35, &t.endOpen, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		e := t.end
		panel.Style(s.Width(340), s.TextColor(ink.text))
		title := "一起听结束了"
		if e.left {
			title = e.partner + " 离开了"
		}
		panel.Children(func() {
			ui.Column().Style(s.Padding(26, 24, 0, 24), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Icon(iconTogether).Style(square(30), s.TextColor(ink.muted), s.Margin(0, 0, 10, 0))
				ui.Text(title).Style(s.FontSize(20), s.FontWeight(700), s.TextAlign(s.Center))
				ui.Text(togetherHeard(e.songs, e.length)).Style(s.FontSize(13.5), s.LineHeight(1.6), s.TextAlign(s.Center), s.Margin(6, 0, 0, 0))
				if e.total > e.length {
					ui.Text("算上以前，一共一起听了 "+togetherLength(e.total)).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center))
				}
			})
			dialogFooter(func() {
				primaryButton("好", nil).AutoFocus().OnClick(func() { t.endOpen = false })
			})
		})
	})
}

// togetherHeard says what the two heard together this time.
func togetherHeard(songs int64, d time.Duration) string {
	if songs > 0 {
		return fmt.Sprintf("这次你们一起听了 %d 首，%s", songs, togetherLength(d))
	}
	return "这次你们一起听了 " + togetherLength(d)
}

// togetherAvatarsWidth is how wide togetherAvatars of size is.
func togetherAvatarsWidth(size float32) float32 {
	return 10 + size + (size + 3) - size/3
}

// togetherAvatars is the two of a room, one over the other, for the bar and
// Now Playing while the listener is in one: pressed, it opens the panel.
// The other's seat is empty until they come in, and greyed while the room
// does not answer.
func (a *app) togetherAvatars(size float32, color s.Color, ring s.Color) ui.Element {
	t := &a.together
	label := now(func() string {
		if t.multi {
			n := max(t.mroom.OnlineCount, 1)
			if n <= 1 {
				return "多人一起听：等好友加入"
			}
			return fmt.Sprintf("多人一起听：%d 人在线", n)
		}
		if t.room.Connected {
			return "和 " + a.togetherPartnerName() + " 一起听"
		}
		return "一起听：等对方加入"
	})
	tip := now(func() string {
		base := label()
		if t.multi && t.mcur.Song != "" {
			if src := a.togetherMultiSongSource(t.mcur); src != "" {
				return base + " · " + src
			}
		}
		return base
	})
	b := ui.ButtonBase().Label(label).Tooltip(tip).FocusRing(false).Style(s.Height(size+10), s.PaddingX(5), s.Radius(999), s.Align(s.Center),
		s.Background(s.Transparent), s.Hover(s.Background(color.Alpha(0.1))), s.Pressed(s.Scale(0.96)), turnCard)
	b.Children(func() {
		a.avatar(a.myImage, size, color.Alpha(0.2))
		type seatState struct {
			multi bool
			ok    bool
			count int
		}
		by(func() seatState {
			if t.multi {
				peers := a.togetherMultiPeers()
				return seatState{multi: true, ok: len(peers) > 0, count: max(t.mroom.OnlineCount, 1)}
			}
			_, ok := a.togetherPartner()
			return seatState{ok: ok}
		}, func(st seatState) {
			seat := ui.Box().Style(square(size+3), s.Radius(999), s.Margin(0, 0, 0, -size/3), centered, s.Shrink(0), s.BorderWidth(1.5), s.BorderColor(ring))
			if !st.ok {
				seat.Style(s.BorderWidth(1.2), s.BorderColor(color.Alpha(0.45)), square(size), s.Margin(0, 0, 0, -size/4))
				return
			}
			if st.multi {
				img := func() string {
					if peers := a.togetherMultiPeers(); len(peers) > 0 {
						return peers[0].ImageURL
					}
					return ""
				}
				seat.Style(s.When(now(func() bool { return t.unstable }), s.Opacity(0.45))).Children(func() {
					a.avatar(img, size, color.Alpha(0.2))
				})
				if st.count > 2 {
					ui.Text(fmt.Sprintf("%d", st.count)).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(color.Alpha(0.8)), s.Margin(0, 2, 0, 4))
				}
				return
			}
			seat.Style(s.When(now(func() bool { return t.unstable }), s.Opacity(0.45))).Children(func() {
				a.avatar(a.partnerImage, size, color.Alpha(0.2))
			})
		})
	})
	return b.OnClick(func() {
		a.growFrom("together", b, 999)
		a.openTogether(nil)
	})
}

// myImage is the listener's picture, and partnerImage the other member's.
func (a *app) myImage() string {
	if a.profile != nil {
		return a.profile.ImageURL
	}
	return ""
}

func (a *app) partnerImage() string {
	other, _ := a.togetherPartner()
	return other.ImageURL
}
